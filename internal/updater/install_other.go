//go:build !windows

package updater

// DetectInstallMode returns "unsupported" on non-Windows hosts where the NSIS
// Windows installer is not applicable.
func DetectInstallMode(_ string) string {
	return InstallModeUnsupported
}

// LaunchInstaller returns ErrUnsupportedPlatform on non-Windows hosts.
func LaunchInstaller(_, _, _ string, _ int, _ bool) error {
	return ErrUnsupportedPlatform
}
