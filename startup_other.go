//go:build !windows

package main

import (
	"fmt"
	"os"
	"runtime"
)

func osDiagnostics() string {
	return "os=" + runtime.GOOS
}

func showFatalErrorDialog(title, message string) {
	_, _ = fmt.Fprintf(os.Stderr, "%s: %s\n", title, message)
}
