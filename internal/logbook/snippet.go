package logbook

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxFTSTerms     = 16
	maxSnippetRunes = 180
)

var logbookStopWords = map[string]struct{}{
	"a": {}, "al": {}, "algo": {}, "and": {}, "are": {}, "como": {}, "con": {}, "cual": {},
	"cuales": {}, "de": {}, "del": {}, "desde": {}, "donde": {}, "el": {}, "ella": {}, "en": {},
	"entre": {}, "es": {}, "esa": {}, "ese": {}, "esta": {}, "este": {}, "esto": {}, "for": {},
	"from": {}, "how": {}, "in": {}, "into": {}, "is": {}, "la": {}, "las": {}, "le": {},
	"lo": {}, "los": {}, "me": {}, "mi": {}, "of": {}, "on": {}, "or": {}, "para": {},
	"por": {}, "que": {}, "quien": {}, "se": {}, "si": {}, "sin": {}, "sobre": {}, "su": {},
	"sus": {}, "the": {}, "to": {}, "un": {}, "una": {}, "unas": {}, "uno": {}, "unos": {},
	"what": {}, "where": {}, "which": {}, "with": {}, "y": {}, "o": {},
}

// protectedTechnicalTokens lists short domain/SQL tokens that must never be dropped as stopwords.
var protectedTechnicalTokens = map[string]struct{}{
	"id": {}, "fk": {}, "sp": {}, "ip": {}, "db": {}, "rut": {}, "iva": {}, "pk": {},
}

type ftsTerm struct {
	isPhrase bool
	tokens   []string // folded tokens: exact word sequence for phrase, or _-split prefix sequence for unquoted
	rawFTS   string   // sanitized FTS5 literal expression
}

type ftsQueryPlan struct {
	terms           []ftsTerm
	hasQuotedPhrase bool
	andExpr         string
	orExpr          string
}

type snippetFieldSpec struct {
	name string
	text string
}

type runeSpan struct {
	start int
	end   int
}

type foldedText struct {
	origRunes   []rune
	foldedRunes []rune
	origStart   []int
	origEnd     []int
	words       []foldedWord
}

type foldedWord struct {
	text  string
	start int // start index in foldedRunes
	end   int // exclusive end index in foldedRunes
}

var snippetFieldPriority = []string{
	"human_note",
	"ai_draft",
	"dependency",
	"native_desc",
	"marker",
	"column_meta",
	"definition",
	"name",
}

func buildFTSPlan(raw string) ftsQueryPlan {
	var plan ftsQueryPlan
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return plan
	}

	var phraseTerms []ftsTerm
	var unquotedRaw []string
	var unquotedFiltered []string

	extractSegmentTokens := func(seg string, allowUnderscoreJoin bool) {
		var cur strings.Builder
		flush := func() {
			if cur.Len() == 0 {
				return
			}
			tok := strings.ToLower(cur.String())
			cur.Reset()
			parts := splitSubTokens(tok)
			if len(parts) == 0 {
				return
			}
			foldedJoined := strings.Join(parts, "_")
			unquotedRaw = append(unquotedRaw, tok)
			if _, protected := protectedTechnicalTokens[foldedJoined]; !protected {
				if _, stop := logbookStopWords[foldedJoined]; stop {
					return
				}
			}
			unquotedFiltered = append(unquotedFiltered, tok)
		}
		for _, r := range seg {
			if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r) || (allowUnderscoreJoin && r == '_') {
				cur.WriteRune(r)
			} else {
				flush()
			}
		}
		flush()
	}

	// Scan for paired "..." phrases; unpaired '"' is treated as a separator.
	for i := 0; i < len(trimmed); {
		if trimmed[i] == '"' {
			closeRel := strings.IndexByte(trimmed[i+1:], '"')
			if closeRel >= 0 {
				inner := trimmed[i+1 : i+1+closeRel]
				pTokens := extractFoldedWords(inner)
				if len(pTokens) > 0 {
					plan.hasQuotedPhrase = true
					phraseTerms = append(phraseTerms, ftsTerm{
						isPhrase: true,
						tokens:   pTokens,
						rawFTS:   `"` + strings.Join(pTokens, " ") + `"`,
					})
				}
				i = i + 1 + closeRel + 1
				continue
			}
			i++
			continue
		}
		nextQuote := strings.IndexByte(trimmed[i:], '"')
		var seg string
		if nextQuote < 0 {
			seg = trimmed[i:]
			i = len(trimmed)
		} else {
			seg = trimmed[i : i+nextQuote]
			i += nextQuote
		}
		extractSegmentTokens(seg, true)
	}

	chosenUnquoted := unquotedFiltered
	if len(chosenUnquoted) == 0 && len(phraseTerms) == 0 {
		chosenUnquoted = unquotedRaw
	}

	seen := make(map[string]struct{}, len(phraseTerms)+len(chosenUnquoted))
	terms := make([]ftsTerm, 0, len(phraseTerms)+len(chosenUnquoted))
	for _, pt := range phraseTerms {
		if _, dup := seen[pt.rawFTS]; dup {
			continue
		}
		seen[pt.rawFTS] = struct{}{}
		terms = append(terms, pt)
		if len(terms) >= maxFTSTerms {
			break
		}
	}

	for _, tok := range chosenUnquoted {
		if len(terms) >= maxFTSTerms {
			break
		}
		parts := splitSubTokens(tok)
		if len(parts) == 0 {
			continue
		}
		expr := `"` + strings.Join(parts, " ") + `"*`
		if _, dup := seen[expr]; dup {
			continue
		}
		seen[expr] = struct{}{}
		terms = append(terms, ftsTerm{
			isPhrase: false,
			tokens:   parts,
			rawFTS:   expr,
		})
	}

	if len(terms) == 0 {
		return plan
	}

	plan.terms = terms
	parts := make([]string, len(terms))
	for i, t := range terms {
		parts[i] = t.rawFTS
	}
	plan.andExpr = strings.Join(parts, " AND ")
	if !plan.hasQuotedPhrase && len(parts) >= 2 {
		plan.orExpr = strings.Join(parts, " OR ")
	}
	return plan
}

func (p ftsQueryPlan) hasTerms() bool {
	return len(p.terms) > 0
}

func wrapFTSColumns(expr string, ftsCols []string) string {
	if expr == "" || len(ftsCols) == 0 {
		return expr
	}
	return "{" + strings.Join(ftsCols, " ") + "} : (" + expr + ")"
}

// splitSubTokens splits an unquoted token on '_' and folds diacritics into FTS-compatible word parts.
func splitSubTokens(tok string) []string {
	return extractFoldedWords(strings.ReplaceAll(tok, "_", " "))
}

func extractFoldedWords(s string) []string {
	ft := newFoldedText(s)
	out := make([]string, 0, len(ft.words))
	for _, w := range ft.words {
		if w.text != "" {
			out = append(out, w.text)
		}
	}
	return out
}

func newFoldedText(s string) foldedText {
	origRunes := []rune(s)
	foldedRunes := make([]rune, 0, len(origRunes))
	origStart := make([]int, 0, len(origRunes))
	origEnd := make([]int, 0, len(origRunes))

	for i, r := range origRunes {
		if unicode.Is(unicode.Mn, r) {
			if n := len(origEnd); n > 0 {
				origEnd[n-1] = i + 1
			}
			continue
		}
		fr := foldLatinRune(r)
		foldedRunes = append(foldedRunes, fr)
		origStart = append(origStart, i)
		origEnd = append(origEnd, i+1)
	}

	var words []foldedWord
	inWord := false
	wStart := 0
	var cur strings.Builder
	for i, r := range foldedRunes {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if !inWord {
				inWord = true
				wStart = i
			}
			cur.WriteRune(r)
		} else if inWord {
			words = append(words, foldedWord{text: cur.String(), start: wStart, end: i})
			cur.Reset()
			inWord = false
		}
	}
	if inWord {
		words = append(words, foldedWord{text: cur.String(), start: wStart, end: len(foldedRunes)})
	}

	return foldedText{
		origRunes:   origRunes,
		foldedRunes: foldedRunes,
		origStart:   origStart,
		origEnd:     origEnd,
		words:       words,
	}
}

func foldLatinRune(r rune) rune {
	r = unicode.ToLower(r)
	switch r {
	case 'á', 'à', 'â', 'ã', 'ä', 'å', 'ā', 'ă', 'ą':
		return 'a'
	case 'ć', 'ĉ', 'ċ', 'č', 'ç':
		return 'c'
	case 'ď', 'đ':
		return 'd'
	case 'é', 'è', 'ê', 'ë', 'ē', 'ĕ', 'ė', 'ę', 'ě':
		return 'e'
	case 'ĝ', 'ğ', 'ġ', 'ģ':
		return 'g'
	case 'ĥ', 'ħ':
		return 'h'
	case 'í', 'ì', 'î', 'ï', 'ĩ', 'ī', 'ĭ', 'į', 'ı':
		return 'i'
	case 'ĵ':
		return 'j'
	case 'ķ':
		return 'k'
	case 'ĺ', 'ļ', 'ľ', 'ŀ', 'ł':
		return 'l'
	case 'ñ', 'ń', 'ņ', 'ň':
		return 'n'
	case 'ó', 'ò', 'ô', 'õ', 'ö', 'ø', 'ō', 'ŏ', 'ő':
		return 'o'
	case 'ŕ', 'ŗ', 'ř':
		return 'r'
	case 'ś', 'ŝ', 'ş', 'š':
		return 's'
	case 'ţ', 'ť', 'ŧ':
		return 't'
	case 'ú', 'ù', 'û', 'ü', 'ũ', 'ū', 'ŭ', 'ů', 'ű', 'ų':
		return 'u'
	case 'ŵ':
		return 'w'
	case 'ý', 'ÿ', 'ŷ':
		return 'y'
	case 'ź', 'ż', 'ž':
		return 'z'
	default:
		return r
	}
}

func findTermSpans(ft foldedText, terms []ftsTerm) []runeSpan {
	if len(ft.words) == 0 || len(terms) == 0 {
		return nil
	}
	var raw []runeSpan
	for _, term := range terms {
		m := len(term.tokens)
		if m == 0 || m > len(ft.words) {
			continue
		}
		for i := 0; i <= len(ft.words)-m; i++ {
			matched := true
			var foldedStart, foldedEnd int
			if term.isPhrase {
				for j := 0; j < m; j++ {
					if ft.words[i+j].text != term.tokens[j] {
						matched = false
						break
					}
				}
				if matched {
					foldedStart = ft.words[i].start
					foldedEnd = ft.words[i+m-1].end
				}
			} else {
				for j := 0; j < m-1; j++ {
					if ft.words[i+j].text != term.tokens[j] {
						matched = false
						break
					}
				}
				if matched {
					last := ft.words[i+m-1]
					pref := term.tokens[m-1]
					if !strings.HasPrefix(last.text, pref) {
						matched = false
					} else {
						foldedStart = ft.words[i].start
						foldedEnd = last.start + utf8.RuneCountInString(pref)
					}
				}
			}
			if matched && foldedStart < foldedEnd && foldedEnd <= len(ft.origEnd) {
				raw = append(raw, runeSpan{
					start: ft.origStart[foldedStart],
					end:   ft.origEnd[foldedEnd-1],
				})
			}
		}
	}
	if len(raw) == 0 {
		return nil
	}
	sort.Slice(raw, func(i, j int) bool {
		if raw[i].start != raw[j].start {
			return raw[i].start < raw[j].start
		}
		return raw[i].end > raw[j].end
	})
	merged := make([]runeSpan, 0, len(raw))
	for _, sp := range raw {
		if len(merged) == 0 {
			merged = append(merged, sp)
			continue
		}
		last := &merged[len(merged)-1]
		if sp.start <= last.end {
			if sp.end > last.end {
				last.end = sp.end
			}
			continue
		}
		merged = append(merged, sp)
	}
	return merged
}

func buildHighlightSnippet(
	fields map[string]string,
	allowedFields map[string]struct{},
	plan ftsQueryPlan,
) (matchedFields []string, snippetField string, segments []HighlightSegment) {
	matchedFields = []string{}
	segments = []HighlightSegment{}
	if !plan.hasTerms() {
		return matchedFields, "", segments
	}

	var bestFT foldedText
	var bestSpans []runeSpan

	for _, fname := range snippetFieldPriority {
		if len(allowedFields) > 0 {
			if _, ok := allowedFields[fname]; !ok {
				continue
			}
		}
		rawText := strings.TrimSpace(fields[fname])
		if rawText == "" {
			continue
		}
		ft := newFoldedText(rawText)
		spans := findTermSpans(ft, plan.terms)
		if len(spans) == 0 {
			continue
		}
		matchedFields = append(matchedFields, fname)
		if snippetField == "" {
			snippetField = fname
			bestFT = ft
			bestSpans = spans
		}
	}

	if snippetField == "" {
		return matchedFields, "", segments
	}
	segments = sliceWindowSegments(bestFT.origRunes, bestSpans, maxSnippetRunes)
	return matchedFields, snippetField, segments
}

func sliceWindowSegments(origRunes []rune, spans []runeSpan, maxRunes int) []HighlightSegment {
	total := len(origRunes)
	if total == 0 || len(spans) == 0 {
		return []HighlightSegment{}
	}

	winStart := 0
	winEnd := total
	if total > maxRunes {
		first := spans[0]
		lead := 45
		winStart = first.start - lead
		if winStart < 0 {
			winStart = 0
		}
		avail := maxRunes
		if winStart > 0 {
			avail -= 3
		}
		winEnd = winStart + avail
		if winEnd < total {
			winEnd -= 3
		} else {
			winEnd = total
			if winEnd > maxRunes {
				winStart = winEnd - (maxRunes - 3)
			} else {
				winStart = 0
			}
		}
		if winEnd <= first.start {
			winStart = first.start
			avail := maxRunes
			if winStart > 0 {
				avail -= 3
			}
			winEnd = winStart + avail
			if winEnd < total {
				winEnd -= 3
			}
			if winEnd > total {
				winEnd = total
			}
		}
		if winStart > 0 {
			for k := 0; k < 12 && winStart+k < first.start; k++ {
				if unicode.IsSpace(origRunes[winStart+k]) {
					next := winStart + k + 1
					if next < first.start && next < winEnd {
						winStart = next
					}
					break
				}
			}
		}
		if winEnd < total {
			for k := 0; k < 12 && winEnd-k > first.end; k++ {
				if unicode.IsSpace(origRunes[winEnd-k-1]) {
					prev := winEnd - k - 1
					if prev >= first.end && prev > winStart {
						winEnd = prev
					}
					break
				}
			}
		}
		// Enforce strict <= maxRunes including any ellipsis markers.
		ellipsisRunes := 0
		if winStart > 0 {
			ellipsisRunes += 3
		}
		if winEnd < total {
			ellipsisRunes += 3
		}
		if (winEnd-winStart)+ellipsisRunes > maxRunes {
			winEnd = winStart + (maxRunes - ellipsisRunes)
			if winEnd <= winStart {
				winEnd = winStart + 1
			}
		}
		// Never split a combining mark (unicode.Mn) from its base rune at window boundaries.
		for winStart < first.start && unicode.Is(unicode.Mn, origRunes[winStart]) {
			winStart++
		}
		for winEnd > winStart+1 && winEnd < total && unicode.Is(unicode.Mn, origRunes[winEnd]) {
			winEnd--
		}
	}

	segments := make([]HighlightSegment, 0, len(spans)*2+1)
	cursor := winStart
	needLead := winStart > 0
	needTrail := winEnd < total

	for _, sp := range spans {
		if sp.end <= winStart {
			continue
		}
		if sp.start >= winEnd {
			break
		}
		s := sp.start
		if s < winStart {
			s = winStart
		}
		e := sp.end
		if e > winEnd {
			e = winEnd
		}
		if s > cursor {
			prefix := string(origRunes[cursor:s])
			if needLead {
				prefix = "..." + prefix
				needLead = false
			}
			segments = append(segments, HighlightSegment{Text: prefix, Match: false})
		} else if needLead {
			segments = append(segments, HighlightSegment{Text: "...", Match: false})
			needLead = false
		}
		if e > s {
			segments = append(segments, HighlightSegment{Text: string(origRunes[s:e]), Match: true})
		}
		cursor = e
	}

	if cursor < winEnd {
		tail := string(origRunes[cursor:winEnd])
		if needLead {
			tail = "..." + tail
			needLead = false
		}
		if needTrail {
			tail += "..."
			needTrail = false
		}
		segments = append(segments, HighlightSegment{Text: tail, Match: false})
	} else if needTrail {
		segments = append(segments, HighlightSegment{Text: "...", Match: false})
	}
	return segments
}

func truncateRunes(s string, maxRunes int) string {
	trimmed := strings.TrimSpace(s)
	if maxRunes <= 0 || trimmed == "" {
		return ""
	}
	runes := []rune(trimmed)
	if len(runes) <= maxRunes {
		return trimmed
	}
	return string(runes[:maxRunes])
}

func previewRunes(s string, maxRunes int) string {
	trimmed := strings.TrimSpace(s)
	if maxRunes <= 0 || trimmed == "" {
		return ""
	}
	runes := []rune(trimmed)
	if len(runes) <= maxRunes {
		return trimmed
	}
	if maxRunes <= 3 {
		return string(runes[:maxRunes])
	}
	return strings.TrimSpace(string(runes[:maxRunes-3])) + "..."
}
