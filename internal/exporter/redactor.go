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
	emailRe      = regexp.MustCompile(`\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}\b`)
	executeAsRe  = regexp.MustCompile(`(?i)\bEXECUTE\s+AS\s+(?:(?:USER|LOGIN)\s*=\s*)?(?:[Nn]?'([^']+)'|"([^"]+)")`)
	domainUserRe = regexp.MustCompile(`\b([A-Za-z][A-Za-z0-9._-]{1,63})\\([A-Za-z][A-Za-z0-9._$-]{1,63})\b`)
	openQueryRe  = regexp.MustCompile(`(?i)\bOPENQUERY\s*\(\s*(?:\[([^\]]+)\]|"([^"]+)"|'([^']+)'|([A-Za-z_][A-Za-z0-9_$-]*))\s*,`)
	fourPartBrRe = regexp.MustCompile(`(?i)\[([A-Za-z0-9._\\,-]{2,128})\]\s*\.\s*(?:\[[^\]]+\]|[A-Za-z_][A-Za-z0-9_$]*)?\s*\.\s*(?:\[[^\]]+\]|[A-Za-z_][A-Za-z0-9_$]*)?\s*\.\s*(?:\[[^\]]+\]|[A-Za-z_][A-Za-z0-9_$]*)(\s*\()?`)
	fourPartUnRe = regexp.MustCompile(`(?i)\b(?:FROM|JOIN|EXEC|EXECUTE|INTO|UPDATE)\s+([A-Za-z_][A-Za-z0-9_$-]{1,63})\s*\.\s*(?:[A-Za-z_][A-Za-z0-9_$]*)?\s*\.\s*(?:[A-Za-z_][A-Za-z0-9_$]*)?\s*\.\s*(?:[A-Za-z_][A-Za-z0-9_$]*)(\s*\()?`)
	cliSrvFlagRe      = regexp.MustCompile(`(?i)\b(?:sqlcmd|bcp|osql|isql)\b[^\r\n;]*?\s-S\s+(?:"([^"]+)"|'([^']+)'|([^\s'"` + "`" + `,;)]+))`)
	cliHostFlgRe      = regexp.MustCompile(`(?i)\b(?:mysql|mysqldump|mariadb|psql|pg_dump)\b[^\r\n;]*?\s(?:-h\s+|--host=|--host\s+)(?:"([^"]+)"|'([^']+)'|([^\s'"` + "`" + `,;)]+))`)
	uriAuthRe         = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.:-]*)://([^/\s'"` + "`" + `;)>]+)`)
	errUserRe         = regexp.MustCompile(`(?i)\b(?:login\s+failed|access\s+denied|password\s+authentication\s+failed|permission\s+denied)\s+for\s+(?:user|login|role)\s+(?:'([^']+)'|"([^"]+)"|([A-Za-z0-9._\\$-]+))(?:@(?:'([^']+)'|"([^"]+)"|([A-Za-z0-9._%-]+)))?`)
	errExecutedAsRe   = regexp.MustCompile(`(?i)\b(?:executed\s+as\s+(?:user|login)\s*:\s*|requested\s+by\s+the\s+login\s+)(?:'([^']+)'|"([^"]+)"|([A-Za-z0-9._\\$-]+))`)
	errLinkedSrvRe    = regexp.MustCompile(`(?i)\b(?:linked\s+server|could\s+not\s+find\s+server|connecting\s+to\s+(?:server|host))\s+(?:"([^"]+)"|'([^']+)'|\[([^\]]+)\])`)
	infraFQDNRe       = regexp.MustCompile(`(?i)\b([A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?)+\.(?:local|internal|corp|lan|intra|priv|home|com|net|org|io|cloud|gov|edu|mil))\b`)
	aliasTokRe        = regexp.MustCompile(`^(?:HOST|IP|LOGIN|EMAIL)_\d+$`)
)

// Redactor deterministically anonymizes server names, hostnames, IP addresses, emails, and logins
// across both structured export headers and SQL routine bodies.
type Redactor struct {
	hosts      map[string]string
	logins     map[string]string
	emails     map[string]string
	ipSeq      int
	hostSeq    int
	loginSeq   int
	emailSeq   int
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
		emails: make(map[string]string),
	}

	hostSet := make(map[string]struct{})
	loginSet := make(map[string]struct{})

	for _, srv := range servers {
		addCandidate(hostSet, srv.Host)
		addCandidate(hostSet, bareHostPart(srv.Host))
		addCandidate(hostSet, fqdnFirstLabel(srv.Host))
		addCandidate(hostSet, srv.Name)
		addCandidate(hostSet, fqdnFirstLabel(srv.Name))
		addCandidate(hostSet, srv.InstanceName)
		addCandidate(loginSet, srv.Username)
	}
	for _, snap := range snapshots {
		addCandidate(hostSet, snap.ClientIP)
		addCandidate(hostSet, snap.ClientHost)
		addCandidate(hostSet, bareHostPart(snap.ClientHost))
		addCandidate(hostSet, fqdnFirstLabel(snap.ClientHost))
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
		if n := strings.TrimSpace(lnk.Name); n != "" &&
			!strings.EqualFold(lnk.LinkType, "job_step") &&
			!strings.EqualFold(lnk.LinkType, "synonym") {
			targets = append(targets, n)
		}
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

// RegisterHost registers raw (and its bare host part and short FQDN label if distinct) as a host/IP alias
// so subsequent RedactText calls deterministically scrub external/linked hosts.
func (r *Redactor) RegisterHost(raw string) {
	if r == nil {
		return
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || isPlaceholderAlias(trimmed) {
		return
	}
	if short := fqdnFirstLabel(trimmed); short != "" && !strings.EqualFold(short, trimmed) {
		r.registerHost(short)
	}
	if bare := bareHostPart(trimmed); bare != "" && !strings.EqualFold(bare, trimmed) {
		r.registerHost(bare)
	}
	r.registerHost(trimmed)
}

var builtInNonRedactedPrincipals = map[string]bool{
	"dbo": true, "guest": true, "public": true, "sys": true, "information_schema": true, "pg_catalog": true,
	"db_owner": true, "db_datareader": true, "db_datawriter": true, "db_ddladmin": true,
	"db_securityadmin": true, "db_accessadmin": true, "db_backupoperator": true,
	"db_denydatareader": true, "db_denydatawriter": true,
	"sysadmin": true, "serveradmin": true, "securityadmin": true, "processadmin": true,
	"setupadmin": true, "bulkadmin": true, "diskadmin": true, "dbcreator": true,
}

// IsBuiltInSQLRole reports whether name is a standard engine-defined schema/role name
// that should not be rewritten inside SQL bodies.
func IsBuiltInSQLRole(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return false
	}
	if builtInNonRedactedPrincipals[lower] {
		return true
	}
	return strings.HasPrefix(lower, "pg_")
}

// RegisterLogin registers an account/login name deterministically (skipping built-in SQL schemas/roles).
func (r *Redactor) RegisterLogin(raw string) {
	if r == nil {
		return
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || IsBuiltInSQLRole(trimmed) {
		return
	}
	r.registerLogin(trimmed)
	// MySQL user@host: also register bare user and non-wildcard host.
	if at := strings.LastIndexByte(trimmed, '@'); at > 0 && at < len(trimmed)-1 {
		userPart := strings.TrimSpace(trimmed[:at])
		hostPart := strings.TrimSpace(trimmed[at+1:])
		if len(userPart) >= 2 && !IsBuiltInSQLRole(userPart) {
			r.registerLogin(userPart)
		}
		if hostPart != "" && hostPart != "%" && !strings.EqualFold(hostPart, "localhost") && !strings.Contains(hostPart, "%") {
			r.RegisterHost(hostPart)
		}
	}
	// Windows DOMAIN\user: also register bare username when >= 3 chars.
	if slash := strings.IndexByte(trimmed, '\\'); slash > 0 && slash < len(trimmed)-1 {
		userPart := strings.TrimSpace(trimmed[slash+1:])
		if len(userPart) >= 3 && !IsBuiltInSQLRole(userPart) {
			r.registerLogin(userPart)
		}
	}
}

// RegisterPrincipals deterministically registers all non-built-in server/database accounts.
func (r *Redactor) RegisterPrincipals(principals []storage.PrincipalRecord) {
	if r == nil || len(principals) == 0 {
		return
	}
	set := make(map[string]struct{}, len(principals))
	for _, p := range principals {
		name := strings.TrimSpace(p.Name)
		if name == "" || IsBuiltInSQLRole(name) {
			continue
		}
		addCandidate(set, name)
	}
	for _, name := range sortedKeys(set) {
		r.RegisterLogin(name)
	}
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

// PreRegisterFromSQL extracts and pre-registers embedded linked servers, 4-part remote hosts,
// CLI -S/-h hosts, URI authorities (host + user), UNC hosts, and connection-string hosts from SQL text
// so earlier comments/labels referencing the same host are anonymized consistently.
func (r *Redactor) PreRegisterFromSQL(text string) {
	if r == nil || text == "" {
		return
	}
	cleaned := scanner.SanitizeSecrets(text)
	r.extractAndRegisterEmbedded(cleaned, false)
}

func (r *Redactor) extractAndRegisterEmbedded(cleaned string, rewriteSingleCharURIUsers bool) string {
	// Ensure embedded IPv4, IPv6, UNC hosts, connection-string hosts, linked servers, CLI flags, and URI authorities are registered.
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
	for _, m := range openQueryRe.FindAllStringSubmatch(cleaned, -1) {
		host := firstNonEmptyGroup(m[1:])
		if host != "" && !IsBuiltInSQLRole(host) {
			r.RegisterHost(host)
		}
	}
	for _, m := range fourPartBrRe.FindAllStringSubmatch(cleaned, -1) {
		if len(m) >= 3 && strings.TrimSpace(m[2]) != "" {
			continue // XML/CLR method call like [dbo].t.doc.value(...)
		}
		host := strings.TrimSpace(m[1])
		if host != "" && !IsBuiltInSQLRole(host) {
			r.RegisterHost(host)
		}
	}
	for _, m := range fourPartUnRe.FindAllStringSubmatch(cleaned, -1) {
		if len(m) >= 3 && strings.TrimSpace(m[2]) != "" {
			continue // method call
		}
		host := strings.TrimSpace(m[1])
		if host != "" && !IsBuiltInSQLRole(host) {
			r.RegisterHost(host)
		}
	}
	for _, m := range cliSrvFlagRe.FindAllStringSubmatch(cleaned, -1) {
		host := stripCLIHostProtoPrefix(firstNonEmptyGroup(m[1:]))
		if host != "" {
			r.RegisterHost(host)
		}
	}
	for _, m := range cliHostFlgRe.FindAllStringSubmatch(cleaned, -1) {
		host := stripCLIHostProtoPrefix(firstNonEmptyGroup(m[1:]))
		if host != "" {
			r.RegisterHost(host)
		}
	}

	cleaned = uriAuthRe.ReplaceAllStringFunc(cleaned, func(full string) string {
		m := uriAuthRe.FindStringSubmatch(full)
		if len(m) < 3 {
			return full
		}
		scheme, auth := m[1], m[2]
		userPart := ""
		hostPort := auth
		hasUserinfo := false
		if at := strings.LastIndexByte(auth, '@'); at >= 0 {
			hasUserinfo = true
			userPart = auth[:at]
			hostPort = auth[at+1:]
		}
		host := extractHostFromAuthority(hostPort)
		if host != "" && !isPlaceholderAlias(host) {
			if ip := net.ParseIP(host); ip != nil {
				r.AnonymizeHost(host)
			} else {
				r.RegisterHost(host)
			}
		}
		if hasUserinfo && userPart != "" {
			user := userPart
			restPass := ""
			if colon := strings.IndexByte(userPart, ':'); colon >= 0 {
				user = userPart[:colon]
				restPass = userPart[colon:]
			}
			user = strings.TrimSpace(user)
			if user != "" && !isPlaceholderAlias(user) && !IsBuiltInSQLRole(user) {
				if len(user) >= 2 {
					r.RegisterLogin(user)
				} else if rewriteSingleCharURIUsers {
					// 1-char URI username (e.g. mysql://u@my-host/db): rewrite inside URI without adding a 1-char global pattern.
					alias := r.anonymizeLoginNoGlobalPattern(user)
					return scheme + "://" + alias + restPass + "@" + hostPort
				}
			}
		}
		return full
	})

	for _, match := range emailRe.FindAllString(cleaned, -1) {
		r.registerEmail(match)
	}
	for _, m := range executeAsRe.FindAllStringSubmatch(cleaned, -1) {
		principal := strings.TrimSpace(m[1])
		if principal == "" && len(m) > 2 {
			principal = strings.TrimSpace(m[2])
		}
		upper := strings.ToUpper(principal)
		if principal == "" || upper == "CALLER" || upper == "SELF" || upper == "OWNER" {
			continue
		}
		r.RegisterLogin(principal)
	}
	for _, idx := range domainUserRe.FindAllStringIndex(cleaned, -1) {
		start, end := idx[0], idx[1]
		if start > 0 && (cleaned[start-1] == '\\' || cleaned[start-1] == ':') {
			continue
		}
		if end < len(cleaned) && cleaned[end] == '\\' {
			continue
		}
		r.RegisterLogin(cleaned[start:end])
	}
	for _, m := range errUserRe.FindAllStringSubmatch(cleaned, -1) {
		user := firstNonEmptyGroup(m[1:4])
		if user != "" && !isPlaceholderAlias(user) && !IsBuiltInSQLRole(user) {
			r.RegisterLogin(user)
		}
		host := firstNonEmptyGroup(m[4:7])
		if host != "" && host != "%" && !strings.EqualFold(host, "localhost") && !isPlaceholderAlias(host) {
			r.RegisterHost(host)
		}
	}
	for _, m := range errExecutedAsRe.FindAllStringSubmatch(cleaned, -1) {
		user := strings.TrimRight(firstNonEmptyGroup(m[1:]), ".,;:")
		if user != "" && !isPlaceholderAlias(user) && !IsBuiltInSQLRole(user) {
			r.RegisterLogin(user)
		}
	}
	for _, m := range errLinkedSrvRe.FindAllStringSubmatch(cleaned, -1) {
		host := firstNonEmptyGroup(m[1:])
		if host != "" && !isPlaceholderAlias(host) && !IsBuiltInSQLRole(host) {
			r.RegisterHost(host)
		}
	}
	for _, idx := range infraFQDNRe.FindAllStringIndex(cleaned, -1) {
		// Skip email domain suffixes (preceded by '@').
		if idx[0] > 0 && cleaned[idx[0]-1] == '@' {
			continue
		}
		host := cleaned[idx[0]:idx[1]]
		if host != "" && !isPlaceholderAlias(host) {
			r.RegisterHost(host)
		}
	}
	return cleaned
}

// RedactText scrubs secrets (passwords/tokens) and deterministically replaces known hosts,
// server names, logins, IPv4/IPv6 addresses, UNC hosts, linked servers, CLI targets, URIs, and connection-string targets.
func (r *Redactor) RedactText(text string) string {
	if text == "" {
		return ""
	}
	cleaned := scanner.SanitizeSecrets(text)
	cleaned = r.extractAndRegisterEmbedded(cleaned, true)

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
	if trimmed == "" || isPlaceholderAlias(trimmed) {
		return trimmed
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
	if trimmed == "" || isPlaceholderAlias(trimmed) {
		return trimmed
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

func (r *Redactor) anonymizeLoginNoGlobalPattern(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || isPlaceholderAlias(trimmed) {
		return trimmed
	}
	lower := strings.ToLower(trimmed)
	if alias, ok := r.logins[lower]; ok {
		return alias
	}
	r.loginSeq++
	alias := fmt.Sprintf("LOGIN_%02d", r.loginSeq)
	r.logins[lower] = alias
	return alias
}

func (r *Redactor) registerEmail(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	lower := strings.ToLower(trimmed)
	if r.emails == nil {
		r.emails = make(map[string]string)
	}
	if alias, ok := r.emails[lower]; ok {
		return alias
	}
	r.emailSeq++
	alias := fmt.Sprintf("EMAIL_%02d", r.emailSeq)
	r.emails[lower] = alias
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
		if isIP {
			if isDigitByte(prev) || (prev == '.' && start > 1 && isDigitByte(s[start-2])) {
				return false
			}
		} else if isWordOrHyphenChar(prev) {
			return false
		}
	}
	if end < len(s) {
		next := s[end]
		if isIP {
			if isDigitByte(next) || (next == '.' && end+1 < len(s) && isDigitByte(s[end+1])) {
				return false
			}
		} else if isWordOrHyphenChar(next) {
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

var genericNonHostLabels = map[string]bool{
	"www": true, "localhost": true, "mail": true, "smtp": true, "ftp": true,
	"http": true, "https": true, "jdbc": true, "select": true, "from": true,
	"where": true, "table": true, "index": true, "order": true, "group": true,
	"user": true, "role": true, "data": true, "type": true, "name": true,
	"code": true, "status": true, "value": true, "date": true, "time": true,
	"count": true, "total": true, "email": true,
}

func isPlaceholderAlias(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	return trimmed == "***REDACTED***" || aliasTokRe.MatchString(trimmed)
}

func fqdnFirstLabel(raw string) string {
	bare := bareHostPart(raw)
	if bare == "" || strings.ContainsRune(bare, '@') || net.ParseIP(bare) != nil {
		return ""
	}
	dot := strings.IndexByte(bare, '.')
	if dot <= 0 {
		return ""
	}
	label := strings.TrimSpace(bare[:dot])
	if len(label) < 2 || IsBuiltInSQLRole(label) || isPlaceholderAlias(label) || genericNonHostLabels[strings.ToLower(label)] {
		return ""
	}
	return label
}

func firstNonEmptyGroup(groups []string) string {
	for _, g := range groups {
		if t := strings.TrimSpace(g); t != "" {
			return t
		}
	}
	return ""
}

func stripCLIHostProtoPrefix(raw string) string {
	trimmed := strings.TrimSpace(raw)
	lower := strings.ToLower(trimmed)
	for _, pfx := range []string{"tcp:", "np:", "lpc:"} {
		if strings.HasPrefix(lower, pfx) {
			return strings.TrimSpace(trimmed[len(pfx):])
		}
	}
	return trimmed
}

func extractHostFromAuthority(hostPort string) string {
	s := strings.TrimSpace(hostPort)
	if idx := strings.IndexAny(s, "?#"); idx >= 0 {
		s = s[:idx]
	}
	if strings.HasPrefix(s, "[") {
		if end := strings.IndexByte(s, ']'); end > 1 {
			return strings.TrimSpace(s[1:end])
		}
	}
	if strings.Count(s, ":") == 1 {
		if colon := strings.IndexByte(s, ':'); colon > 0 {
			s = s[:colon]
		}
	}
	return strings.TrimSpace(strings.Trim(s, "[]"))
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
