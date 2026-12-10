package main

import (
	"bytes"
	"errors"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tejonmap/internal/app"
)

type failingStderrWriter struct{}

func (failingStderrWriter) Write([]byte) (int, error) {
	return 0, errors.New("invalid stderr handle")
}

func TestWailsLogSanitizesAndTruncates(t *testing.T) {
	var buf bytes.Buffer
	origOut, origFlags := log.Writer(), log.Flags()
	t.Cleanup(func() { log.SetOutput(origOut); log.SetFlags(origFlags) })
	log.SetOutput(&buf)
	log.SetFlags(0)

	wailsLog{}.Error("frontend error: password=hunter2secret " + strings.Repeat("x", 5000))
	got := buf.String()
	if !strings.HasPrefix(got, "[wails error] frontend error:") {
		t.Fatalf("expected level-tagged line, got %q", got[:60])
	}
	if strings.Contains(got, "hunter2secret") {
		t.Fatalf("expected secret to be sanitized, got %q", got[:120])
	}
	if len(got) > maxWailsLogMessage+100 {
		t.Fatalf("expected message truncated near %d bytes, got %d", maxWailsLogMessage, len(got))
	}
}

func TestInitDiagnosticLogContinuesWhenFallbackFails(t *testing.T) {
	var fileBuf bytes.Buffer
	w := newDiagnosticLogWriter(&fileBuf, failingStderrWriter{})
	logger := log.New(w, "", 0)
	logger.Println("tejonmap diagnostic event")
	if !strings.Contains(fileBuf.String(), "tejonmap diagnostic event") {
		t.Fatalf("expected primary file writer to receive log even when stderr fails, got %q", fileBuf.String())
	}
}

func TestInitDiagnosticLogCreatesAndTruncatesLargeFile(t *testing.T) {
	origOut := log.Writer()
	origFlags := log.Flags()
	t.Cleanup(func() {
		log.SetOutput(origOut)
		log.SetFlags(origFlags)
	})

	dir := t.TempDir()
	logPath := filepath.Join(dir, "tejonmap.log")

	f, err := initDiagnosticLog(dir)
	if err != nil {
		t.Fatalf("initDiagnosticLog initial: %v", err)
	}
	log.Print("startup diagnostic check")
	_ = f.Close()

	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("ReadFile initial log: %v", err)
	}
	if !strings.Contains(string(data), "startup diagnostic check") {
		t.Fatalf("expected log message in %s, got %q", logPath, string(data))
	}

	// Write > 2 MiB and verify initDiagnosticLog truncates it.
	if err := os.WriteFile(logPath, make([]byte, maxDiagnosticLogBytes+1024), 0o600); err != nil {
		t.Fatalf("WriteFile oversized log: %v", err)
	}
	f2, err := initDiagnosticLog(dir)
	if err != nil {
		t.Fatalf("initDiagnosticLog after oversize: %v", err)
	}
	log.Print("fresh log after truncate")
	_ = f2.Close()

	info, err := os.Stat(logPath)
	if err != nil {
		t.Fatalf("Stat truncated log: %v", err)
	}
	if info.Size() >= maxDiagnosticLogBytes {
		t.Fatalf("expected oversized log to be truncated, got size %d", info.Size())
	}
}

func TestNewBindingsAppOptionsBindsServiceWithLifecycleExemptions(t *testing.T) {
	svc := &app.Service{}
	opts := newBindingsAppOptions(svc)
	if opts == nil {
		t.Fatal("expected non-nil options")
	}
	if opts.OnStartup == nil || opts.OnShutdown == nil {
		t.Fatalf("expected OnStartup and OnShutdown exemptions to be wired for bindings inspection")
	}
	if len(opts.Bind) != 1 {
		t.Fatalf("expected 1 bound service, got %d", len(opts.Bind))
	}
	if gotType, wantType := reflect.TypeOf(opts.Bind[0]), reflect.TypeOf(svc); gotType != wantType {
		t.Fatalf("expected bound service type %v, got %v", wantType, gotType)
	}
}

func TestResolveWebviewUserDataDirUsesLocalCacheSubdir(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("LOCALAPPDATA", tmp)
	t.Setenv("XDG_CACHE_HOME", tmp)

	dir := resolveWebviewUserDataDir()
	if dir == "" {
		t.Fatal("expected non-empty WebView2 user data directory")
	}
	if !strings.HasSuffix(filepath.Clean(dir), filepath.Join("TejonMap", "WebView2")) {
		t.Fatalf("expected path ending in TejonMap/WebView2, got %q", dir)
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		t.Fatalf("expected WebView2 user data dir %q to exist as directory, err=%v", dir, err)
	}
}

func TestDisableWebviewGPUDefaultsTrueAndHonorsOverrides(t *testing.T) {
	origArgs := os.Args
	t.Cleanup(func() { os.Args = origArgs })
	os.Args = []string{"TejonMap.exe"}

	t.Setenv("TEJONMAP_DISABLE_GPU", "")
	t.Setenv("TEJONMAP_ENABLE_GPU", "")
	if !disableWebviewGPU() {
		t.Fatal("expected disableWebviewGPU() to default to true for Windows stability")
	}

	t.Setenv("TEJONMAP_ENABLE_GPU", "1")
	if disableWebviewGPU() {
		t.Fatal("expected TEJONMAP_ENABLE_GPU=1 to opt into GPU acceleration")
	}

	t.Setenv("TEJONMAP_DISABLE_GPU", "1")
	if !disableWebviewGPU() {
		t.Fatal("expected TEJONMAP_DISABLE_GPU=1 to override TEJONMAP_ENABLE_GPU=1")
	}

	t.Setenv("TEJONMAP_DISABLE_GPU", "")
	t.Setenv("TEJONMAP_ENABLE_GPU", "")
	os.Args = []string{"TejonMap.exe", "--enable-gpu"}
	if disableWebviewGPU() {
		t.Fatal("expected --enable-gpu flag to opt into GPU acceleration")
	}
}
