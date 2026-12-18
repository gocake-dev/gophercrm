package model

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// aeoURLPattern matches bare http(s) URLs inside prose. Closing brackets and
// quotes end the match because answers routinely wrap links in markdown or
// parentheses.
var aeoURLPattern = regexp.MustCompile(`https?://[^\s<>"')\]]+`)

// aeoURLTrailingPunctuation is stripped from the tail of an extracted URL: a
// link at the end of a sentence would otherwise swallow the full stop.
const aeoURLTrailingPunctuation = `.,;:)]`

// aeoCitationDomainMaxLength is the width of aeo_citations.domain.
const aeoCitationDomainMaxLength = 255

// AEOMentions is the outcome of scanning one answer for the brand and its
// competitors.
type AEOMentions struct {
	// BrandMentioned is true when the brand name or one of its aliases occurs.
	BrandMentioned bool
	// FirstMentionPos is the rune offset of the earliest brand hit, -1 when
	// the brand is absent.
	FirstMentionPos int
	// Competitors maps each mentioned competitor to its occurrence count.
	Competitors map[string]int
}

// DetectAEOMentions scans an answer for the brand (name and aliases) and for
// every competitor. Matching is case-insensitive and bounded by unicode word
// boundaries, so "Acme" matches neither "Acmerica" nor "Acmes".
func DetectAEOMentions(text string, brandTerms, competitors []string) AEOMentions {
	result := AEOMentions{FirstMentionPos: -1, Competitors: map[string]int{}}
	haystack := lowerRunes(text)
	for _, term := range brandTerms {
		count, pos := countTermInRunes(haystack, term)
		if count == 0 {
			continue
		}
		result.BrandMentioned = true
		if result.FirstMentionPos == -1 || pos < result.FirstMentionPos {
			result.FirstMentionPos = pos
		}
	}
	for _, competitor := range competitors {
		name := strings.TrimSpace(competitor)
		if count, _ := countTermInRunes(haystack, name); count > 0 {
			result.Competitors[name] += count
		}
	}
	return result
}

// countTermInRunes reports how often term occurs in the lowered haystack as a
// whole word, and the rune offset of the first occurrence (-1 when absent).
func countTermInRunes(haystack []rune, term string) (count, firstPos int) {
	firstPos = -1
	needle := lowerRunes(strings.TrimSpace(term))
	if len(needle) == 0 {
		return 0, -1
	}
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if !runesEqualAt(haystack, needle, i) || !isWordBoundary(haystack, i, i+len(needle)) {
			continue
		}
		count++
		if firstPos == -1 {
			firstPos = i
		}
		// Skip past this occurrence so overlapping matches are not counted twice.
		i += len(needle) - 1
	}
	return count, firstPos
}

func runesEqualAt(haystack, needle []rune, offset int) bool {
	for j, r := range needle {
		if haystack[offset+j] != r {
			return false
		}
	}
	return true
}

// isWordBoundary reports whether the runes flanking [start,end) are non-word
// runes. It is unicode-aware, unlike regexp's ASCII-only \b.
func isWordBoundary(haystack []rune, start, end int) bool {
	if start > 0 && isWordRune(haystack[start-1]) {
		return false
	}
	return end >= len(haystack) || !isWordRune(haystack[end])
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

// lowerRunes lowercases rune by rune, preserving the rune count so offsets in
// the lowered slice map straight back onto the original text.
func lowerRunes(s string) []rune {
	runes := []rune(s)
	for i, r := range runes {
		runes[i] = unicode.ToLower(r)
	}
	return runes
}

// AEOSource is one source an answer pointed at.
type AEOSource struct {
	URL    string
	Domain string
}

// ExtractAEOCitations collects the sources of an answer: the URLs the engine
// supplied natively plus every URL found in the prose, deduplicated and each
// reduced to its domain. A source whose host does not fit the domain column is
// skipped, never truncated: a cut host would name somebody else.
func ExtractAEOCitations(text string, native []string) []AEOSource {
	raw := append(append([]string{}, native...), aeoURLPattern.FindAllString(text, -1)...)
	sources := make([]AEOSource, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, candidate := range raw {
		cleaned := strings.TrimRight(strings.TrimSpace(candidate), aeoURLTrailingPunctuation)
		if cleaned == "" || seen[cleaned] {
			continue
		}
		seen[cleaned] = true
		domain := aeoURLDomain(cleaned)
		if domain == "" || len(domain) > aeoCitationDomainMaxLength {
			continue
		}
		sources = append(sources, AEOSource{URL: cleaned, Domain: domain})
	}
	return sources
}

// aeoURLDomain reduces an absolute http(s) URL to its bare host: lowercased,
// without port or a leading "www.". Anything else yields "".
func aeoURLDomain(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
}

// aeoDomainOwned reports whether domain is one of the owned domains or a
// subdomain of one, so blog.acme.com counts as acme.com.
func aeoDomainOwned(domain string, owned []string) bool {
	for _, candidate := range owned {
		if candidate = NormalizeDomain(candidate); candidate != "" && (domain == candidate || strings.HasSuffix(domain, "."+candidate)) {
			return true
		}
	}
	return false
}
