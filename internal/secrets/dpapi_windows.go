//go:build windows

package secrets

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// DataProtector seals and unseals small secrets using platform protection (e.g., Windows DPAPI).
type DataProtector interface {
	Protect(plain []byte) ([]byte, error)
	Unprotect(cipher []byte) ([]byte, error)
}

type windowsDPAPI struct{}

// NewWindowsDPAPI returns a DataProtector backed by Windows DPAPI for the current user.
func NewWindowsDPAPI() DataProtector {
	return windowsDPAPI{}
}

func toDataBlob(data []byte) windows.DataBlob {
	if len(data) == 0 {
		return windows.DataBlob{}
	}
	return windows.DataBlob{
		Size: uint32(len(data)),
		Data: &data[0],
	}
}

func (windowsDPAPI) Protect(plain []byte) ([]byte, error) {
	inBlob := toDataBlob(plain)
	var outBlob windows.DataBlob

	err := windows.CryptProtectData(
		&inBlob,
		nil,
		nil,
		0,
		nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN,
		&outBlob,
	)
	runtime.KeepAlive(plain)
	if err != nil {
		return nil, fmt.Errorf("dpapi protect: %w", err)
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(outBlob.Data)))

	out := make([]byte, outBlob.Size)
	if outBlob.Size > 0 {
		copy(out, unsafe.Slice(outBlob.Data, outBlob.Size))
	}
	return out, nil
}

func (windowsDPAPI) Unprotect(cipher []byte) ([]byte, error) {
	if len(cipher) == 0 {
		return nil, fmt.Errorf("%w: empty dpapi payload", ErrDecryptFailed)
	}

	inBlob := toDataBlob(cipher)
	var outBlob windows.DataBlob

	err := windows.CryptUnprotectData(
		&inBlob,
		nil,
		nil,
		0,
		nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN,
		&outBlob,
	)
	runtime.KeepAlive(cipher)
	if err != nil {
		return nil, fmt.Errorf("%w: dpapi unprotect: %v", ErrDecryptFailed, err)
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(outBlob.Data)))

	out := make([]byte, outBlob.Size)
	if outBlob.Size > 0 {
		copy(out, unsafe.Slice(outBlob.Data, outBlob.Size))
	}
	return out, nil
}
