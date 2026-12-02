package main

import (
	"embed"
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"tejonmap/internal/app"
	"tejonmap/internal/scanner"
	"tejonmap/internal/scanner/mssql"
	"tejonmap/internal/scanner/postgres"
	"tejonmap/internal/secrets"
	"tejonmap/internal/storage"
)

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

func main() {
	appDir, err := resolveAppDataDir()
	if err != nil {
		log.Fatalf("initialize data directory: %v", err)
	}

	vault, err := secrets.NewVault(appDir, secrets.NewOSKeyring(), secrets.NewWindowsDPAPI())
	if err != nil {
		log.Fatalf("initialize secrets vault: %v", err)
	}

	store, err := storage.Open(filepath.Join(appDir, "tejonmap.db"), vault)
	if err != nil {
		log.Fatalf("open local catalog store: %v", err)
	}
	defer func() {
		if closeErr := store.Close(); closeErr != nil {
			log.Printf("close local catalog store: %v", closeErr)
		}
	}()

	registry := scanner.NewRegistry()
	registry.Register(mssql.New())
	registry.Register(postgres.New())

	svc := app.NewService(store, vault, registry)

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
		OnStartup:        svc.Startup,
		OnShutdown:       svc.Shutdown,
		Bind: []any{
			svc,
		},
		Windows: &windows.Options{
			Theme: windows.Dark,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
