package main

import (
	"context"
	"embed"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"tejonmap/internal/app"
	"tejonmap/internal/buildinfo"
	"tejonmap/internal/scanner"
	"tejonmap/internal/scanner/mssql"
	"tejonmap/internal/scanner/mysql"
	"tejonmap/internal/scanner/postgres"
	"tejonmap/internal/secrets"
	"tejonmap/internal/storage"
	"tejonmap/internal/updater"
)

const maxDiagnosticLogBytes = 2 << 20 // 2 MiB

//go:embed all:frontend/dist
var assets embed.FS

func resolveAppDataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		base = os.Getenv("APPDATA")
	}
	if base == "" {
		base = "."
	}
	appDir := filepath.Join(base, "TejonMap")
	if err := secrets.EnsureRestrictedDir(appDir); err != nil {
		return "", err
	}
	return appDir, nil
}

func newDiagnosticLogWriter(primary, fallback io.Writer) io.Writer {
	// Write to the log file first so an invalid console/stderr handle never stops file logging.
	return io.MultiWriter(primary, fallback)
}

func initDiagnosticLog(appDir string) (*os.File, error) {
	logPath := filepath.Join(appDir, "tejonmap.log")
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if info, err := os.Stat(logPath); err == nil && info.Size() > maxDiagnosticLogBytes {
		flags = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	}
	f, err := os.OpenFile(logPath, flags, 0o600)
	if err != nil {
		return nil, err
	}
	log.SetOutput(newDiagnosticLogWriter(f, os.Stderr))
	log.SetFlags(log.LstdFlags | log.LUTC)
	return f, nil
}

const maxWailsLogMessage = 2000

// wailsLog routes Wails runtime logs, including frontend window.runtime.LogError reports,
// into the sanitized diagnostic log instead of the invisible GUI-process stdout.
type wailsLog struct{}

func (wailsLog) write(level, message string) {
	if len(message) > maxWailsLogMessage {
		message = message[:maxWailsLogMessage] + "…"
	}
	log.Printf("[wails %s] %s", level, scanner.SanitizeSecrets(message))
}

func (l wailsLog) Print(message string)   { l.write("print", message) }
func (l wailsLog) Trace(message string)   { l.write("trace", message) }
func (l wailsLog) Debug(message string)   { l.write("debug", message) }
func (l wailsLog) Info(message string)    { l.write("info", message) }
func (l wailsLog) Warning(message string) { l.write("warning", message) }
func (l wailsLog) Error(message string)   { l.write("error", message) }
func (l wailsLog) Fatal(message string) {
	l.write("fatal", message)
	os.Exit(1)
}

func fatalStartup(title, message string) {
	safe := scanner.SanitizeSecrets(message)
	showFatalErrorDialog(title, safe)
	log.Fatalf("%s: %s", title, safe)
}

func resolveWebviewUserDataDir() string {
	base, err := os.UserCacheDir()
	if err != nil || strings.TrimSpace(base) == "" {
		base = strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	}
	if base == "" {
		return ""
	}
	dir := filepath.Join(base, "TejonMap", "WebView2")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return ""
	}
	return dir
}

func disableWebviewGPU() bool {
	if strings.TrimSpace(os.Getenv("TEJONMAP_DISABLE_GPU")) == "1" {
		return true
	}
	for _, arg := range os.Args[1:] {
		if strings.EqualFold(strings.TrimSpace(arg), "--disable-gpu") {
			return true
		}
	}
	if strings.TrimSpace(os.Getenv("TEJONMAP_ENABLE_GPU")) == "1" {
		return false
	}
	for _, arg := range os.Args[1:] {
		if strings.EqualFold(strings.TrimSpace(arg), "--enable-gpu") {
			return false
		}
	}
	// Software rendering avoids Windows 10/11 laptop iGPU/DWM taskbar freezes in WebView2.
	return true
}

func newBindingsAppOptions(svc *app.Service) *options.App {
	return &options.App{
		OnStartup:  svc.Startup,
		OnShutdown: svc.Shutdown,
		Bind: []any{
			svc,
		},
	}
}

func main() {
	// Skip runtime AppData, vault, and SQLite startup when Wails only inspects bound Go methods.
	if isBindingsBuild {
		if err := wails.Run(newBindingsAppOptions(&app.Service{})); err != nil {
			log.Fatalf("generate wails bindings: %v", err)
		}
		return
	}

	appDir, err := resolveAppDataDir()
	if err != nil {
		fatalStartup("TejonMap Startup Error", fmt.Sprintf("initialize data directory: %v", err))
	}

	// Best-effort sweep of any leftover temporary installer directories from previous updates.
	_ = updater.CleanupStaleUpdateDirs(os.TempDir())

	if logFile, logErr := initDiagnosticLog(appDir); logErr != nil {
		log.Printf("warning: open diagnostic log: %s", scanner.SanitizeSecrets(logErr.Error()))
	} else {
		defer func() {
			_ = logFile.Close()
		}()
	}

	gpuDisabled := disableWebviewGPU()
	// One line per launch so a field report can be tied to an exact build, render mode and runtime.
	log.Printf("startup: version=%s gpu_disabled=%t %s",
		buildinfo.FormatDisplay(buildinfo.Current()), gpuDisabled, osDiagnostics())

	vault, err := secrets.NewVault(appDir, secrets.NewOSKeyring(), secrets.NewWindowsDPAPI())
	if err != nil {
		fatalStartup("TejonMap Startup Error", fmt.Sprintf("initialize secrets vault: %v", err))
	}

	store, err := storage.Open(filepath.Join(appDir, "tejonmap.db"), vault)
	if err != nil {
		fatalStartup("TejonMap Startup Error", fmt.Sprintf("open local catalog store: %v", err))
	}
	defer func() {
		if closeErr := store.Close(); closeErr != nil {
			log.Printf("close local catalog store: %s", scanner.SanitizeSecrets(closeErr.Error()))
		}
	}()

	registry := scanner.NewRegistry()
	registry.Register(mssql.New())
	registry.Register(postgres.New())
	registry.Register(mysql.New(storage.EngineMySQL))
	registry.Register(mysql.New(storage.EngineMariaDB))

	svc := app.NewService(store, vault, registry)
	var appCtx atomic.Pointer[context.Context]

	err = wails.Run(&options.App{
		Title:     "TejonMap",
		Width:     1280,
		Height:    800,
		MinWidth:  1024,
		MinHeight: 680,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 30, G: 43, B: 60, A: 255},
		Logger:           wailsLog{},
		OnStartup: func(ctx context.Context) {
			appCtx.Store(&ctx)
			svc.Startup(ctx)
		},
		OnBeforeClose: func(ctx context.Context) bool {
			return app.HandleBeforeClose(ctx, svc, func(title, message, exitBtn, stayBtn string) (string, error) {
				return wailsruntime.MessageDialog(ctx, wailsruntime.MessageDialogOptions{
					Type:          wailsruntime.QuestionDialog,
					Title:         title,
					Message:       message,
					Buttons:       []string{exitBtn, stayBtn},
					DefaultButton: stayBtn,
					CancelButton:  stayBtn,
				})
			})
		},
		OnShutdown: svc.Shutdown,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "com.tejonmap.desktop.singleinstance",
			OnSecondInstanceLaunch: func(_ options.SecondInstanceData) {
				if p := appCtx.Load(); p != nil && *p != nil {
					wailsruntime.WindowUnminimise(*p)
					wailsruntime.Show(*p)
				}
			},
		},
		Bind: []any{
			svc,
		},
		Windows: &windows.Options{
			Theme:                               windows.Dark,
			DisablePinchZoom:                    true,
			ResizeDebounceMS:                    50,
			WebviewUserDataPath:                 resolveWebviewUserDataDir(),
			WebviewGpuIsDisabled:                gpuDisabled,
			WebviewDisableRendererCodeIntegrity: true,
			OnSuspend: func() {
				log.Print("power: suspend")
				_ = svc.CancelScan("")
				_ = svc.CancelReadOnlyQuery("")
				_ = svc.CancelQueryExport("")
			},
			OnResume: func() {
				log.Print("power: resume")
			},
		},
	})
	if err != nil {
		_ = store.Close()
		fatalStartup("TejonMap Error", fmt.Sprintf("run application: %v", err))
	}
}
