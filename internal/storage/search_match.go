package storage

import (
	"strings"
	"unicode"
)

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

// MatchesExactWordCI reports whether needle appears in haystack (case-insensitive)
// bounded by non-word runes (letters, digits, and '_' count as word runes).
func MatchesExactWordCI(haystack, needle string) bool {
	if haystack == "" || needle == "" {
		return false
	}
	_, ok := findExactWordRuneIndex(haystack, needle)
	return ok
}

func findExactWordRuneIndex(haystack, needle string) (int, bool) {
	hRunes := []rune(strings.ToLower(haystack))
	nRunes := []rune(strings.ToLower(strings.TrimSpace(needle)))
	nLen := len(nRunes)
	if nLen == 0 || len(hRunes) < nLen {
		return -1, false
	}
	needLeftBoundary := isWordRune(nRunes[0])
	needRightBoundary := isWordRune(nRunes[nLen-1])

	limit := len(hRunes) - nLen
	for i := 0; i <= limit; i++ {
		if hRunes[i] != nRunes[0] {
			continue
		}
		match := true
		for j := 1; j < nLen; j++ {
			if hRunes[i+j] != nRunes[j] {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		if needLeftBoundary && i > 0 && isWordRune(hRunes[i-1]) {
			continue
		}
		if needRightBoundary && i+nLen < len(hRunes) && isWordRune(hRunes[i+nLen]) {
			continue
		}
		return i, true
	}
	return -1, false
}

// ExtractMatchSnippet returns a compact single-line excerpt around needle in text.
// Uses rune slices so Unicode case-folding differences (e.g. Turkish İ) cannot panic.
func ExtractMatchSnippet(text, needle string, exact bool) string {
	trimmedNeedle := strings.TrimSpace(needle)
	if text == "" || trimmedNeedle == "" {
		return ""
	}
	origRunes := []rune(text)
	lowerRunes := []rune(strings.ToLower(text))
	needleRunes := []rune(strings.ToLower(trimmedNeedle))
	if len(needleRunes) == 0 || len(lowerRunes) < len(needleRunes) {
		return ""
	}

	idx := -1
	if exact {
		if pos, ok := findExactWordRuneIndex(text, trimmedNeedle); ok {
			idx = pos
		}
	} else {
		limit := len(lowerRunes) - len(needleRunes)
		for i := 0; i <= limit; i++ {
			if lowerRunes[i] != needleRunes[0] {
				continue
			}
			match := true
			for j := 1; j < len(needleRunes); j++ {
				if lowerRunes[i+j] != needleRunes[j] {
					match = false
					break
				}
			}
			if match {
				idx = i
				break
			}
		}
	}
	if idx < 0 {
		return ""
	}

	// Map onto origRunes safely even if ToLower changed rune count (e.g. İ -> i + combining dot).
	source := origRunes
	if len(origRunes) != len(lowerRunes) {
		source = lowerRunes
	}
	start := idx - 40
	if start < 0 {
		start = 0
	}
	end := idx + len(needleRunes) + 80
	if end > len(source) {
		end = len(source)
	}
	snippet := strings.Join(strings.Fields(string(source[start:end])), " ")
	if start > 0 {
		snippet = "..." + snippet
	}
	if end < len(source) {
		snippet = snippet + "..."
	}
	return snippet
}
