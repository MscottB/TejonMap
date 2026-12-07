//go:build windows

package updater

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const uninstallRegistryKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\TejonMap`

// DetectInstallMode reports whether exePath is running from TejonMap's per-user
// Windows installation directory ("installed") or as a standalone executable ("portable").
func DetectInstallMode(exePath string) string {
	trimmed := strings.TrimSpace(exePath)
	if trimmed == "" {
		return InstallModePortable
	}
	exeDir := filepath.Clean(filepath.Dir(trimmed))

	if regDir := readInstalledLocation(); regDir != "" {
		if strings.EqualFold(exeDir, filepath.Clean(regDir)) {
			return InstallModeInstalled
		}
	}

	if localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localAppData != "" {
		defaultDir := filepath.Clean(filepath.Join(localAppData, "Programs", "TejonMap"))
		if strings.EqualFold(exeDir, defaultDir) {
			return InstallModeInstalled
		}
	}

	return InstallModePortable
}

func readInstalledLocation() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, uninstallRegistryKey, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer func() {
		_ = k.Close()
	}()
	val, _, err := k.GetStringValue("InstallLocation")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(val)
}

// LaunchInstaller starts the verified NSIS installer detached with language, PID wait,
// and temporary directory cleanup flags.
func LaunchInstaller(installerPath, tempDir, locale string, currentPID int, isInstalled bool) error {
	cleanInstaller := filepath.Clean(strings.TrimSpace(installerPath))
	if cleanInstaller == "" || cleanInstaller == "." {
		return errors.New("installer path is required")
	}
	if _, err := os.Stat(cleanInstaller); err != nil {
		return fmt.Errorf("installer not found: %w", err)
	}

	cleanTemp := filepath.Clean(strings.TrimSpace(tempDir))
	if !strings.HasPrefix(filepath.Base(cleanTemp), UpdateDirPrefix) {
		return errors.New("invalid update temp directory")
	}

	lang := "es"
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(locale)), "en") {
		lang = "en"
	}

	args := make([]string, 0, 4)
	if isInstalled {
		args = append(args, "/UPDATE")
	}
	args = append(args,
		"/LANG="+lang,
		"/WAITPID="+strconv.Itoa(currentPID),
		"/CLEANUP="+cleanTemp,
	)

	cmd := exec.Command(cleanInstaller, args...)
	cmd.Dir = cleanTemp
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("launch installer: %w", err)
	}
	if cmd.Process != nil {
		_ = cmd.Process.Release()
	}
	return nil
}
