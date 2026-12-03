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

var (
	ipv4Re       = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	ipv6Bracket  = regexp.MustCompile(`\[([0-9a-fA-F:]{2,})\]`)
	ipv6BareRe   = regexp.MustCompile(`(?:[0-9a-fA-F]{0,4}:){2,7}[0-9a-fA-F]{0,4}`)
	uncHostRe    = regexp.MustCompile(`\\\\([A-Za-z0-9._-]{2,})\\`)
	connHostRe   = regexp.MustCompile(`(?i)\b(?:server|data\s+source|host)\s*=\s*([^;'"\s\r\n]+)`)
)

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

// NewRedactorWithLinks initializes a Redactor and pre-registers all external link target hosts
// so linked FQDNs (e.g. srv.corp.local) are registered before routine SQL bodies are scrubbed.
func NewRedactorWithLinks(
	servers []storage.ServerRecord,
	snapshots []storage.SessionSnapshotRecord,
	links []storage.ExternalLinkRecord,
) *Redactor {
	return NewRedactorWithTargets(servers, snapshots, links, nil)
}

// NewRedactorWithTargets pre-registers all server, session, external link, and code-reference
// target hosts deterministically before any SQL routine body or metadata is scrubbed.
func NewRedactorWithTargets(
	servers []storage.ServerRecord,
	snapshots []storage.SessionSnapshotRecord,
	links []storage.ExternalLinkRecord,
	codeRefs []storage.CodeReferenceRecord,
) *Redactor {
	r := NewRedactor(servers, snapshots)
	targets := make([]string, 0, len(links)*2+len(codeRefs))
	for _, lnk := range links {
		if h := strings.TrimSpace(lnk.TargetHost); h != "" {
			targets = append(targets, h)
		}
		if h := extractHostFromTargetString(lnk.TargetRaw); h != "" {
			targets = append(targets, h)
		}
	}
	for _, ref := range codeRefs {
		if h := strings.TrimSpace(ref.TargetServerRaw); h != "" {
			targets = append(targets, h)
		}
	}
	sort.Slice(targets, func(i, j int) bool {
		li, lj := strings.ToLower(targets[i]), strings.ToLower(targets[j])
		if li != lj {
			return li < lj
		}
		return targets[i] < targets[j]
	})
	for _, h := range targets {
		r.RegisterHost(h)
	}
	return r
}

func extractHostFromTargetString(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if m := connHostRe.FindStringSubmatch(trimmed); len(m) > 1 {
		return strings.TrimSpace(m[1])
	}
	if strings.Contains(trimmed, "://") {
		withoutScheme := trimmed[strings.Index(trimmed, "://")+3:]
		if slash := strings.IndexByte(withoutScheme, '/'); slash >= 0 {
			withoutScheme = withoutScheme[:slash]
		}
		if at := strings.LastIndexByte(withoutScheme, '@'); at >= 0 {
			withoutScheme = withoutScheme[at+1:]
		}
		return strings.TrimSpace(strings.Trim(withoutScheme, "[]"))
	}
	return ""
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
// server names, logins, IPv4/IPv6 addresses, UNC hosts, and connection-string targets.
func (r *Redactor) RedactText(text string) string {
	if text == "" {
		return ""
	}
	cleaned := scanner.SanitizeSecrets(text)

	// Ensure embedded IPv4, IPv6, UNC hosts, and connection-string hosts are deterministically registered.
	for _, match := range ipv4Re.FindAllString(cleaned, -1) {
		if isValidIPv4(match) {
			r.AnonymizeHost(match)
		}
	}
	for _, m := range ipv6Bracket.FindAllStringSubmatch(cleaned, -1) {
		if len(m) > 1 {
			if ip := net.ParseIP(strings.TrimSpace(m[1])); ip != nil && ip.To4() == nil {
				r.AnonymizeHost(m[1])
			}
		}
	}
	for _, match := range ipv6BareRe.FindAllString(cleaned, -1) {
		if strings.Count(match, ":") >= 2 {
			if ip := net.ParseIP(strings.TrimSpace(match)); ip != nil && ip.To4() == nil {
				r.AnonymizeHost(match)
			}
		}
	}
	for _, m := range uncHostRe.FindAllStringSubmatch(cleaned, -1) {
		if len(m) > 1 {
			r.RegisterHost(m[1])
		}
	}
	for _, m := range connHostRe.FindAllStringSubmatch(cleaned, -1) {
		if len(m) > 1 {
			r.RegisterHost(m[1])
		}
	}

	// Left-side FQDN label expansion: if a registered FQDN (containing '.') appears preceded by
	// DNS labels (e.g., mail.srv.corp.local), register the full left-extended FQDN as its own alias.
	// shortcut: right-side suffix of short host names not expanded because it collides with 4-part SQL identifiers; upgrade only with full SQL parser.
	r.registerLeftExtendedFQDNs(cleaned)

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

func (r *Redactor) registerLeftExtendedFQDNs(cleaned string) {
	r.ensureSortedPatterns()
	lower := asciiLowerString(cleaned)
	var extra []string
	for _, p := range r.patterns {
		if p.isIP || !strings.ContainsRune(p.asciiLowerRaw, '.') {
			continue
		}
		plen := len(p.asciiLowerRaw)
		for idx := 0; idx+plen <= len(lower); {
			found := strings.Index(lower[idx:], p.asciiLowerRaw)
			if found < 0 {
				break
			}
			pos := idx + found
			if pos > 1 && lower[pos-1] == '.' && isWordOrHyphenChar(lower[pos-2]) && hasRedactBoundary(cleaned, pos, pos+plen, false) {
				fullStart := pos
				cursor := pos
				for cursor > 1 && lower[cursor-1] == '.' {
					labelEnd := cursor - 1
					labelStart := labelEnd
					for labelStart > 0 && isWordOrHyphenChar(lower[labelStart-1]) {
						labelStart--
					}
					if labelStart == labelEnd {
						break
					}
					fullStart = labelStart
					cursor = labelStart
				}
				if fullStart < pos && hasRedactBoundary(cleaned, fullStart, pos+plen, false) {
					extra = append(extra, cleaned[fullStart:pos+plen])
				}
			}
			idx = pos + plen
		}
	}
	sort.Slice(extra, func(i, j int) bool {
		li, lj := strings.ToLower(extra[i]), strings.ToLower(extra[j])
		if li != lj {
			return li < lj
		}
		return extra[i] < extra[j]
	})
	for _, fqdn := range extra {
		r.registerHost(fqdn)
	}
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
