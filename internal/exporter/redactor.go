package exporter

import (
	"fmt"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

var ipv4Re = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)

// Redactor deterministically anonymizes server names, hostnames, IP addresses, and logins
// across both structured export headers and SQL routine bodies.
type Redactor struct {
	hosts      map[string]string
	logins     map[string]string
	ipSeq      int
	hostSeq    int
	loginSeq   int
	patterns   []redactEntry
	dirtyOrder bool
}

type redactEntry struct {
	asciiLowerRaw string
	alias         string
	isIP          bool
}

// NewRedactor initializes deterministic host/IP/login aliases from known servers and session snapshots.
func NewRedactor(servers []storage.ServerRecord, snapshots []storage.SessionSnapshotRecord) *Redactor {
	r := &Redactor{
		hosts:  make(map[string]string),
		logins: make(map[string]string),
	}

	hostSet := make(map[string]struct{})
	loginSet := make(map[string]struct{})

	for _, srv := range servers {
		addCandidate(hostSet, srv.Host)
		addCandidate(hostSet, bareHostPart(srv.Host))
		addCandidate(hostSet, srv.Name)
		addCandidate(loginSet, srv.Username)
	}
	for _, snap := range snapshots {
		addCandidate(hostSet, snap.ClientIP)
		addCandidate(hostSet, snap.ClientHost)
		addCandidate(hostSet, bareHostPart(snap.ClientHost))
		addCandidate(loginSet, snap.LoginName)
	}

	sortedHosts := sortedKeys(hostSet)
	for _, h := range sortedHosts {
		r.registerHost(h)
	}

	sortedLogins := sortedKeys(loginSet)
	for _, l := range sortedLogins {
		r.registerLogin(l)
	}

	return r
}

// RegisterHost registers raw (and its bare host part if distinct) as a host/IP alias
// so subsequent RedactText calls deterministically scrub external/linked hosts.
func (r *Redactor) RegisterHost(raw string) {
	if r == nil {
		return
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return
	}
	if bare := bareHostPart(trimmed); bare != "" && !strings.EqualFold(bare, trimmed) {
		r.registerHost(bare)
	}
	r.registerHost(trimmed)
}

// AnonymizeHost returns a deterministic alias (IP_XX or HOST_XX) for host.
func (r *Redactor) AnonymizeHost(host string) string {
	trimmed := strings.TrimSpace(host)
	if trimmed == "" {
		return ""
	}
	lower := strings.ToLower(trimmed)
	if alias, ok := r.hosts[lower]; ok {
		return alias
	}
	return r.registerHost(trimmed)
}

// AnonymizeLogin returns a deterministic alias (LOGIN_XX) for login.
func (r *Redactor) AnonymizeLogin(login string) string {
	trimmed := strings.TrimSpace(login)
	if trimmed == "" {
		return ""
	}
	lower := strings.ToLower(trimmed)
	if alias, ok := r.logins[lower]; ok {
		return alias
	}
	return r.registerLogin(trimmed)
}

// RedactText scrubs secrets (passwords/tokens) and deterministically replaces known hosts,
// server names, logins, and any embedded IPv4 addresses.
func (r *Redactor) RedactText(text string) string {
	if text == "" {
		return ""
	}
	cleaned := scanner.SanitizeSecrets(text)

	// Ensure any IPv4 literal inside SQL/connection strings is deterministically registered.
	for _, match := range ipv4Re.FindAllString(cleaned, -1) {
		if isValidIPv4(match) {
			r.AnonymizeHost(match)
		}
	}

	r.ensureSortedPatterns()
	if len(r.patterns) == 0 {
		return cleaned
	}

	lowerCleaned := asciiLowerString(cleaned)
	var b strings.Builder
	b.Grow(len(cleaned))

	pos := 0
	for pos < len(cleaned) {
		matched := false
		for _, p := range r.patterns {
			plen := len(p.asciiLowerRaw)
			if pos+plen > len(cleaned) {
				continue
			}
			if lowerCleaned[pos:pos+plen] != p.asciiLowerRaw {
				continue
			}
			if !hasRedactBoundary(cleaned, pos, pos+plen, p.isIP) {
				continue
			}
			b.WriteString(p.alias)
			pos += plen
			matched = true
			break
		}
		if !matched {
			_, size := utf8.DecodeRuneInString(cleaned[pos:])
			if size <= 0 {
				size = 1
			}
			b.WriteString(cleaned[pos : pos+size])
			pos += size
		}
	}
	return b.String()
}

func (r *Redactor) registerHost(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	lower := strings.ToLower(trimmed)
	asciiLower := asciiLowerString(trimmed)
	if alias, ok := r.hosts[lower]; ok {
		return alias
	}

	bare := bareHostPart(trimmed)
	isIP := net.ParseIP(bare) != nil
	var alias string
	if isIP {
		// Reuse alias of bare IP if already registered.
		if bare != "" && strings.ToLower(bare) != lower {
			if bareAlias, ok := r.hosts[strings.ToLower(bare)]; ok {
				r.hosts[lower] = bareAlias
				r.patterns = append(r.patterns, redactEntry{asciiLowerRaw: asciiLower, alias: bareAlias, isIP: true})
				r.dirtyOrder = true
				return bareAlias
			}
		}
		r.ipSeq++
		alias = fmt.Sprintf("IP_%02d", r.ipSeq)
	} else {
		r.hostSeq++
		alias = fmt.Sprintf("HOST_%02d", r.hostSeq)
	}

	r.hosts[lower] = alias
	r.patterns = append(r.patterns, redactEntry{asciiLowerRaw: asciiLower, alias: alias, isIP: isIP})
	r.dirtyOrder = true
	return alias
}

func (r *Redactor) registerLogin(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	lower := strings.ToLower(trimmed)
	if alias, ok := r.logins[lower]; ok {
		return alias
	}
	r.loginSeq++
	alias := fmt.Sprintf("LOGIN_%02d", r.loginSeq)
	r.logins[lower] = alias
	r.patterns = append(r.patterns, redactEntry{asciiLowerRaw: asciiLowerString(trimmed), alias: alias, isIP: false})
	r.dirtyOrder = true
	return alias
}

func (r *Redactor) ensureSortedPatterns() {
	if !r.dirtyOrder {
		return
	}
	sort.Slice(r.patterns, func(i, j int) bool {
		if len(r.patterns[i].asciiLowerRaw) != len(r.patterns[j].asciiLowerRaw) {
			return len(r.patterns[i].asciiLowerRaw) > len(r.patterns[j].asciiLowerRaw)
		}
		return r.patterns[i].asciiLowerRaw < r.patterns[j].asciiLowerRaw
	})
	r.dirtyOrder = false
}

func asciiLowerString(s string) string {
	buf := []byte(s)
	for i, b := range buf {
		if b >= 'A' && b <= 'Z' {
			buf[i] = b + ('a' - 'A')
		}
	}
	return string(buf)
}

func hasRedactBoundary(s string, start, end int, isIP bool) bool {
	if start > 0 {
		prev := s[start-1]
		if isWordOrHyphenChar(prev) {
			return false
		}
		if isIP && prev == '.' && start > 1 && isDigitByte(s[start-2]) {
			return false
		}
	}
	if end < len(s) {
		next := s[end]
		if isWordOrHyphenChar(next) {
			return false
		}
		if isIP && next == '.' && end+1 < len(s) && isDigitByte(s[end+1]) {
			return false
		}
	}
	return true
}

func isWordOrHyphenChar(b byte) bool {
	return (b >= 'a' && b <= 'z') ||
		(b >= 'A' && b <= 'Z') ||
		(b >= '0' && b <= '9') ||
		b == '_' || b == '-'
}

func isDigitByte(b byte) bool {
	return b >= '0' && b <= '9'
}

func bareHostPart(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if idx := strings.IndexByte(s, ','); idx >= 0 {
		s = s[:idx]
	}
	if strings.Count(s, ":") == 1 {
		if idx := strings.IndexByte(s, ':'); idx >= 0 {
			s = s[:idx]
		}
	}
	if idx := strings.IndexByte(s, '\\'); idx >= 0 {
		s = s[:idx]
	}
	return strings.TrimSpace(s)
}

func isValidIPv4(s string) bool {
	parts := strings.Split(s, ".")
	if len(parts) != 4 {
		return false
	}
	for _, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil || v < 0 || v > 255 {
			return false
		}
	}
	return true
}

func addCandidate(set map[string]struct{}, val string) {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return
	}
	set[trimmed] = struct{}{}
}

func sortedKeys(set map[string]struct{}) []string {
	// Deduplicate case-insensitively while preserving deterministic canonical selection.
	byLower := make(map[string]string, len(set))
	for k := range set {
		lower := strings.ToLower(k)
		if prev, exists := byLower[lower]; !exists || k < prev {
			byLower[lower] = k
		}
	}
	out := make([]string, 0, len(byLower))
	for _, v := range byLower {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		li, lj := strings.ToLower(out[i]), strings.ToLower(out[j])
		if li != lj {
			return li < lj
		}
		return out[i] < out[j]
	})
	return out
}
