//go:build !windows

package secrets

import "errors"

var errDPAPIUnsupported = errors.New("windows DPAPI is only supported on Windows")

type unsupportedDPAPI struct{}

// NewWindowsDPAPI returns a stub DataProtector on non-Windows hosts so unit
// tests with mock protectors can compile and run on Linux and macOS.
func NewWindowsDPAPI() DataProtector {
	return unsupportedDPAPI{}
}

func (unsupportedDPAPI) Protect([]byte) ([]byte, error) {
	return nil, errDPAPIUnsupported
}

func (unsupportedDPAPI) Unprotect([]byte) ([]byte, error) {
	return nil, errDPAPIUnsupported
}
