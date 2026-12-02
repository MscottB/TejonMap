package main

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
