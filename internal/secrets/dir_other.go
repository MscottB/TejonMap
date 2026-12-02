//go:build !windows

package secrets

import (
	"errors"
	"fmt"
	"os"
)

// EnsureRestrictedDir creates path if missing with owner-only (0700) permissions on Unix hosts.
func EnsureRestrictedDir(path string) error {
	if path == "" {
		return errors.New("directory path must not be empty")
	}
	if err := os.MkdirAll(path, 0o700); err != nil {
		return fmt.Errorf("create directory: %w", err)
	}
	if err := os.Chmod(path, 0o700); err != nil {
		return fmt.Errorf("chmod directory: %w", err)
	}
	return nil
}
