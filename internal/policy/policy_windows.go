//go:build windows

package policy

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows/registry"
)

const registryPolicyPath = `SOFTWARE\Policies\Pergamio\TejonMap`

type windowsRegistryReader struct{}

// NewSystemProvider returns a read-only Provider reading HKLM\SOFTWARE\Policies\Pergamio\TejonMap
// with fallback to DefaultPolicyFilePath().
func NewSystemProvider() Provider {
	return systemProvider{
		filePath:  DefaultPolicyFilePath(),
		regReader: windowsRegistryReader{},
	}
}

func (windowsRegistryReader) Read() (RegistryValues, error) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, registryPolicyPath, registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) || errors.Is(err, os.ErrNotExist) {
			return RegistryValues{}, nil
		}
		return RegistryValues{}, fmt.Errorf("open HKLM\\%s: %w", registryPolicyPath, err)
	}
	defer func() {
		_ = k.Close()
	}()

	var vals RegistryValues
	var errs []error

	if org, orgErr := readRegistryString(k, "OrganizationName", "organization_name"); orgErr != nil {
		errs = append(errs, orgErr)
	} else {
		vals.OrganizationName = org
	}

	boolFields := []struct {
		primary  string
		fallback string
		target   **bool
	}{
		{primary: "BlockAmberOverride", fallback: "block_amber_override", target: &vals.BlockAmberOverride},
		{primary: "DisableAdHocQueries", fallback: "disable_adhoc_queries", target: &vals.DisableAdHocQueries},
		{primary: "RequireTicketForAmber", fallback: "require_ticket_for_amber", target: &vals.RequireTicketForAmber},
		{primary: "RequireTLSStrict", fallback: "require_tls_strict", target: &vals.RequireTLSStrict},
		{primary: "DisableRemoteAI", fallback: "disable_remote_ai", target: &vals.DisableRemoteAI},
		{primary: "EnforceHostRedaction", fallback: "enforce_host_redaction", target: &vals.EnforceHostRedaction},
		{primary: "DisableUpdateChecks", fallback: "disable_update_checks", target: &vals.DisableUpdateChecks},
	}

	for _, f := range boolFields {
		b, bErr := readRegistryDWORD(k, f.primary, f.fallback)
		if bErr != nil {
			errs = append(errs, bErr)
			continue
		}
		*f.target = b
	}

	return vals, errors.Join(errs...)
}

func readRegistryDWORD(k registry.Key, names ...string) (*bool, error) {
	for _, name := range names {
		val, valType, err := k.GetIntegerValue(name)
		if err != nil {
			if errors.Is(err, registry.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("read registry DWORD %q: %w", name, err)
		}
		if valType != registry.DWORD {
			return nil, fmt.Errorf("registry value %q must be REG_DWORD (got type %d)", name, valType)
		}
		b := val != 0
		return &b, nil
	}
	return nil, nil
}

func readRegistryString(k registry.Key, names ...string) (*string, error) {
	for _, name := range names {
		val, valType, err := k.GetStringValue(name)
		if err != nil {
			if errors.Is(err, registry.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("read registry string %q: %w", name, err)
		}
		if valType != registry.SZ {
			return nil, fmt.Errorf("registry value %q must be REG_SZ (got type %d)", name, valType)
		}
		return &val, nil
	}
	return nil, nil
}
