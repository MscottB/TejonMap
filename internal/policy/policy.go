package policy

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"tejonmap/internal/storage"
)

const (
	// SourceNone indicates no machine-level enterprise policy was found.
	SourceNone = "none"
	// SourceRegistry indicates policy configuration loaded solely from Windows Registry.
	SourceRegistry = "registry"
	// SourceFile indicates policy configuration loaded solely from policy.json.
	SourceFile = "file"
	// SourceRegistryAndFile indicates policy.json was loaded with Windows Registry overrides.
	SourceRegistryAndFile = "registry+file"
	// SourceInvalidFileFailSafe indicates policy.json could not be parsed and fail-safe restrictions were applied.
	SourceInvalidFileFailSafe = "invalid_file_failsafe"
)

// EnterprisePolicy describes machine-level read-only governance restrictions configured by IT.
type EnterprisePolicy struct {
	Active                bool   `json:"active"`
	Source                string `json:"source"`
	OrganizationName      string `json:"organization_name,omitempty"`
	BlockAmberOverride    bool   `json:"block_amber_override"`
	DisableAdHocQueries   bool   `json:"disable_adhoc_queries"`
	RequireTicketForAmber bool   `json:"require_ticket_for_amber"`
	RequireTLSStrict      bool   `json:"require_tls_strict"`
	DisableRemoteAI       bool   `json:"disable_remote_ai"`
	EnforceHostRedaction  bool   `json:"enforce_host_redaction"`
	DisableUpdateChecks   bool   `json:"disable_update_checks"`
	Warning               string `json:"warning,omitempty"`
}

// RegistryValues holds optional per-field machine policy values.
// Pointer fields distinguish an absent entry from an explicit false or empty string.
type RegistryValues struct {
	OrganizationName      *string `json:"organization_name"`
	BlockAmberOverride    *bool   `json:"block_amber_override"`
	DisableAdHocQueries   *bool   `json:"disable_adhoc_queries"`
	RequireTicketForAmber *bool   `json:"require_ticket_for_amber"`
	RequireTLSStrict      *bool   `json:"require_tls_strict"`
	DisableRemoteAI       *bool   `json:"disable_remote_ai"`
	EnforceHostRedaction  *bool   `json:"enforce_host_redaction"`
	DisableUpdateChecks   *bool   `json:"disable_update_checks"`
}

// RegistryReader reads machine-level enterprise policy overrides from an OS policy store.
type RegistryReader interface {
	Read() (RegistryValues, error)
}

// Provider supplies the current machine-level enterprise policy.
type Provider interface {
	Current() EnterprisePolicy
}

type staticProvider struct {
	policy EnterprisePolicy
}

// NewStaticProvider returns a Provider that always yields p, primarily for unit tests.
func NewStaticProvider(p EnterprisePolicy) Provider {
	return staticProvider{policy: p}
}

func (s staticProvider) Current() EnterprisePolicy {
	return s.policy
}

type systemProvider struct {
	filePath  string
	regReader RegistryReader
}

func (s systemProvider) Current() EnterprisePolicy {
	return LoadFromSources(s.filePath, s.regReader)
}

// DefaultPolicyFilePath returns the read-only fallback policy JSON path
// (%PROGRAMDATA%\Inkun\TejonMap\policy.json on Windows).
func DefaultPolicyFilePath() string {
	if base := strings.TrimSpace(os.Getenv("PROGRAMDATA")); base != "" {
		return filepath.Join(base, "Inkun", "TejonMap", "policy.json")
	}
	if runtime.GOOS == "windows" {
		if base := strings.TrimSpace(os.Getenv("ALLUSERSPROFILE")); base != "" {
			return filepath.Join(base, "Inkun", "TejonMap", "policy.json")
		}
		return filepath.Join(`C:\ProgramData`, "Inkun", "TejonMap", "policy.json")
	}
	return filepath.Join("/etc", "inkun", "tejonmap", "policy.json")
}

// LoadFromSources loads enterprise policy from filePath and overlays any values from regReader.
// Registry values take per-field precedence over file values. If filePath exists but is invalid JSON
// or unreadable, conservative fail-safe restrictions are activated before applying registry overrides.
func LoadFromSources(filePath string, regReader RegistryReader) EnterprisePolicy {
	p := EnterprisePolicy{Source: SourceNone}

	fileLoaded := false
	fileFailed := false
	if cleanPath := strings.TrimSpace(filePath); cleanPath != "" {
		vals, found, err := readPolicyFile(cleanPath)
		if err != nil {
			fileFailed = true
			activateFailSafe(&p, SourceInvalidFileFailSafe, fmt.Sprintf("invalid enterprise policy file %q: fail-safe restrictions applied (%v)", cleanPath, err))
		} else if found && hasAnyConfig(vals) {
			fileLoaded = true
			applyValues(&p, vals)
		}
	}

	regApplied := false
	regFailed := false
	if regReader != nil {
		regVals, err := regReader.Read()
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			regFailed = true
			regMsg := fmt.Sprintf("enterprise policy registry read error: fail-safe restrictions applied (%v)", err)
			if p.Warning == "" {
				activateFailSafe(&p, p.Source, regMsg)
			} else {
				log.Printf("warning: %s", regMsg)
				p.Warning = p.Warning + "; " + regMsg
			}
		}
		if hasAnyConfig(regVals) || (fileLoaded && regVals.OrganizationName != nil) {
			regApplied = true
			applyValues(&p, regVals)
		}
	}

	switch {
	case fileFailed:
		p.Source = SourceInvalidFileFailSafe
	case regApplied && fileLoaded:
		p.Source = SourceRegistryAndFile
	case regApplied || regFailed:
		if fileLoaded {
			p.Source = SourceRegistryAndFile
		} else {
			p.Source = SourceRegistry
		}
	case fileLoaded:
		p.Source = SourceFile
	default:
		p.Source = SourceNone
	}

	p.Active = p.Source != SourceNone ||
		p.OrganizationName != "" ||
		p.BlockAmberOverride ||
		p.DisableAdHocQueries ||
		p.RequireTicketForAmber ||
		p.RequireTLSStrict ||
		p.DisableRemoteAI ||
		p.EnforceHostRedaction ||
		p.DisableUpdateChecks ||
		p.Warning != ""

	return p
}

func readPolicyFile(path string) (RegistryValues, bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return RegistryValues{}, false, nil
		}
		return RegistryValues{}, true, err
	}

	// Strip optional UTF-8 BOM written by Windows editors/PowerShell before parsing JSON.
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return RegistryValues{}, true, errors.New("policy JSON must be a non-empty object")
	}

	var vals RegistryValues
	if err := json.Unmarshal(trimmed, &vals); err != nil {
		return RegistryValues{}, true, err
	}
	return vals, true, nil
}

func activateFailSafe(p *EnterprisePolicy, source string, warning string) {
	log.Printf("warning: %s", warning)
	if source != "" {
		p.Source = source
	}
	p.BlockAmberOverride = true
	p.DisableAdHocQueries = true
	p.DisableUpdateChecks = true
	p.DisableRemoteAI = true
	p.EnforceHostRedaction = true
	p.RequireTLSStrict = true
	p.Warning = warning
}

func hasAnyConfig(v RegistryValues) bool {
	return v.BlockAmberOverride != nil ||
		v.DisableAdHocQueries != nil ||
		v.RequireTicketForAmber != nil ||
		v.RequireTLSStrict != nil ||
		v.DisableRemoteAI != nil ||
		v.EnforceHostRedaction != nil ||
		v.DisableUpdateChecks != nil ||
		(v.OrganizationName != nil && strings.TrimSpace(*v.OrganizationName) != "")
}

func applyValues(p *EnterprisePolicy, v RegistryValues) {
	if v.OrganizationName != nil {
		p.OrganizationName = strings.TrimSpace(*v.OrganizationName)
	}
	if v.BlockAmberOverride != nil {
		p.BlockAmberOverride = *v.BlockAmberOverride
	}
	if v.DisableAdHocQueries != nil {
		p.DisableAdHocQueries = *v.DisableAdHocQueries
	}
	if v.RequireTicketForAmber != nil {
		p.RequireTicketForAmber = *v.RequireTicketForAmber
	}
	if v.RequireTLSStrict != nil {
		p.RequireTLSStrict = *v.RequireTLSStrict
	}
	if v.DisableRemoteAI != nil {
		p.DisableRemoteAI = *v.DisableRemoteAI
	}
	if v.EnforceHostRedaction != nil {
		p.EnforceHostRedaction = *v.EnforceHostRedaction
	}
	if v.DisableUpdateChecks != nil {
		p.DisableUpdateChecks = *v.DisableUpdateChecks
	}
}

// ValidateStrictTLS enforces RequireTLSStrict policy rules against a connection's TLS settings.
// Consistent with scanner/mssql and scanner/postgres, an empty tlsMode normalizes to storage.TLSTrue.
// Only verified TLS ("true" or "strict") with trustCert == false is permitted; unrecognized modes fail closed.
func ValidateStrictTLS(tlsMode storage.TLSMode, trustCert bool) error {
	mode := tlsMode
	if mode == "" {
		mode = storage.TLSTrue
	}
	switch mode {
	case storage.TLSTrue, storage.TLSStrict:
		if trustCert {
			return errors.New("enterprise strict TLS policy prohibits trust_server_cert")
		}
		return nil
	case storage.TLSDisable, storage.TLSLegacyTLS10:
		return fmt.Errorf("enterprise strict TLS policy prohibits tls_mode %q", mode)
	default:
		return fmt.Errorf("enterprise strict TLS policy rejects unrecognized tls_mode %q", tlsMode)
	}
}

// IsLoopbackURL reports whether rawURL is an http or https URL targeting localhost or a loopback IP.
func IsLoopbackURL(rawURL string) bool {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return false
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.User != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}
	host := u.Hostname()
	if host == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
