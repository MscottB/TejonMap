//go:build windows

package main

import (
	"fmt"
	"unsafe"

	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

var (
	user32DLL       = windows.NewLazySystemDLL("user32.dll")
	procMessageBoxW = user32DLL.NewProc("MessageBoxW")
)

const (
	mbOK        = 0x00000000
	mbIconError = 0x00000010
)

// osDiagnostics reports the Windows build and installed WebView2 runtime for the startup log line.
func osDiagnostics() string {
	v := windows.RtlGetVersion()
	wv, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString("")
	if err != nil || wv == "" {
		wv = "unknown"
	}
	return fmt.Sprintf("windows=%d.%d.%d webview2=%s", v.MajorVersion, v.MinorVersion, v.BuildNumber, wv)
}

func showFatalErrorDialog(title, message string) {
	if err := procMessageBoxW.Find(); err != nil {
		return
	}
	titlePtr, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return
	}
	msgPtr, err := windows.UTF16PtrFromString(message)
	if err != nil {
		return
	}
	_, _, _ = procMessageBoxW.Call(
		0,
		uintptr(unsafe.Pointer(msgPtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		uintptr(mbOK|mbIconError),
	)
}
