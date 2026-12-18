package fasthtmlparser

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Readability's patterns, as .NET reads them (RegexOptions.IgnoreCase | CultureInvariant). Go's regexp differs in
// what these use: (?i) lets 's' match 'ſ' (U+017F), which .NET does not ('k' matches the Kelvin sign in both);
// \s, \w and \b are ASCII in Go and Unicode in .NET (where a char outside the BMP is two surrogates, no word char);
// '$' also matches before a final '\n' in .NET; and RE2 has no lookahead. netPattern writes a .NET pattern for Go,
// and the ones that need more are written by hand below.

// netSpaceClass is .NET's \s: char.IsWhiteSpace.
const netSpaceClass = `[\t\n\v\f\r\x{85}\p{Z}]`

// netPattern compiles a .NET case-insensitive pattern: ASCII letters match their two cases ('k' the Kelvin sign
// too), other letters by Go's (?i), \s is .NET's. Only for patterns whose letters are outside [...] classes.
func netPattern(pattern string) *regexp.Regexp {
	var b strings.Builder
	inClass := false
	for i := 0; i < len(pattern); {
		c := pattern[i]
		switch {
		case c == '\\' && i+1 < len(pattern):
			if pattern[i+1] == 's' && !inClass {
				b.WriteString(netSpaceClass)
			} else {
				b.WriteString(pattern[i : i+2])
			}
			i += 2
			continue
		case c == '[':
			inClass = true
		case c == ']':
			inClass = false
		case !inClass && isASCIILetter(c):
			lower, upper := c|0x20, c&^0x20
			b.WriteByte('[')
			b.WriteByte(lower)
			b.WriteByte(upper)
			if lower == 'k' {
				b.WriteString(`\x{212A}`)
			}
			b.WriteByte(']')
			i++
			continue
		case !inClass && c >= utf8.RuneSelf:
			r, size := utf8.DecodeRuneInString(pattern[i:])
			if unicode.IsLetter(r) {
				b.WriteString("(?i:" + string(r) + ")")
			} else {
				b.WriteString(pattern[i : i+size])
			}
			i += size
			continue
		}
		b.WriteByte(c)
		i++
	}
	return regexp.MustCompile(b.String())
}

// netDot is one .NET '.': a UTF-16 char that is not '\n' (a char outside the BMP is two, so one '.' does not
// match it; '.*' does, as [^\n]*).
const netDot = `[^\n\x{10000}-\x{10FFFF}]`

var (
	hiddenStyle         = netPattern(`display\s*:\s*none|visibility\s*:\s*hidden`)
	videosPattern       = netPattern(`\/\/(www\.)?((dailymotion|youtube|youtube-nocookie|player\.vimeo|v\.qq|bilibili|live` + netDot + `bilibili)\.com|(archive|upload\.wikimedia)\.org|player\.twitch\.tv)`)
	adWordsPattern      = netPattern(`^(ad(vertising|vertisement)?|pub(licité)?|werb(ung)?|广告|Реклама|Anuncio)\n?$`)
	loadingWordsPattern = netPattern(`^((loading|正在加载|Загрузка|chargement|cargando)(…|\.\.\.)?)\n?$`)
	metaNamePattern     = netPattern(`^\s*(?:(dc|dcterm|og|twitter|parsely|weibo:(article|webpage))\s*[-\.:]\s*)?(author|creator|pub-date|description|title|site_name|date|image|image:src)\s*$`)

	// the title (no case)
	separatorPattern           = regexp.MustCompile(` [\|\-–—\\\/>»] `)
	hierarchicalPattern        = regexp.MustCompile(` [\\\/>»] `)
	beforeLastSeparatorPattern = regexp.MustCompile(`([^\n]*)[\|\-–—\\\/>»] [^\n]*`)
	afterFirstSeparatorPattern = regexp.MustCompile(`[^\|\-–—\\\/>»]*[\|\-–—\\\/>»]([^\n]*)`)
	separatorCharsPattern      = regexp.MustCompile(`[\|\-–—\\\/>»]+`)
	netSpacesPattern           = regexp.MustCompile(netSpaceClass + `+`)
)

// The class and id patterns are alternations of ASCII words: matched as .NET matches them case-insensitively (an
// ASCII letter, or the Kelvin sign for 'k'; not 'ſ' for 's'), without the regexp engine, which took half the time.
var (
	unlikelyPattern = literalPattern("-ad-", "ai2html", "banner", "breadcrumbs", "combx", "comment", "community",
		"cover-wrap", "disqus", "extra", "footer", "gdpr", "header", "legends", "menu", "related", "remark", "replies",
		"rss", "shoutbox", "sidebar", "skyscraper", "social", "sponsor", "supplemental", "ad-break", "agegate",
		"pagination", "pager", "popup", "yom-remote")
	maybeCandidatePattern = literalPattern("and", "article", "body", "column", "content", "main", "mathjax", "shadow")
	positivePattern       = literalPattern("article", "body", "content", "entry", "hentry", "h-entry", "main", "page",
		"pagination", "post", "text", "blog", "story")
	// and ^hid$| hid$| hid |^hid , see matchNegative
	negativePattern = literalPattern("-ad-", "hidden", "banner", "combx", "comment", "com-", "contact", "footer", "gdpr",
		"masthead", "media", "meta", "outbrain", "promo", "related", "scroll", "share", "shoutbox", "sidebar",
		"skyscraper", "sponsor", "shopping", "tags", "widget")
	bylinePattern = literalPattern("byline", "author", "dateline", "writtenby", "p-author")
)

// literalWords is a set of ASCII words, found in one pass: the words by their first byte.
type literalWords struct {
	byFirst [256][]string
}

func literalPattern(words ...string) *literalWords {
	w := &literalWords{}
	for _, word := range words {
		w.byFirst[word[0]] = append(w.byFirst[word[0]], word)
	}
	return w
}

// foldForLiterals: the ASCII letters of s in lower case and the Kelvin sign as 'k'; nothing else changes.
func foldForLiterals(s string) string {
	plain := true
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 'A' && c <= 'Z' || c == 0xE2 {
			plain = false
			break
		}
	}
	if plain {
		return s
	}
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z':
			c += 'a' - 'A'
		case c == 0xE2 && i+2 < len(s) && s[i+1] == 0x84 && s[i+2] == 0xAA: // U+212A
			b = append(b, 'k')
			i += 2
			continue
		}
		b = append(b, c)
	}
	return string(b)
}

// MatchString reports whether s holds one of the words.
func (w *literalWords) MatchString(s string) bool { return w.matchFolded(foldForLiterals(s)) }

func (w *literalWords) matchFolded(folded string) bool {
	for i := 0; i < len(folded); i++ {
		for _, word := range w.byFirst[folded[i]] {
			if strings.HasPrefix(folded[i:], word) {
				return true
			}
		}
	}
	return false
}

// matchNegative is Readability's negative pattern on a class or an id, with its "hid" anchors ('$' of .NET: at the
// end or before a final '\n').
func matchNegative(s string) bool {
	f := foldForLiterals(s)
	if negativePattern.matchFolded(f) || strings.Contains(f, " hid ") || strings.HasPrefix(f, "hid ") {
		return true
	}
	f = strings.TrimSuffix(f, "\n")
	return f == "hid" || strings.HasSuffix(f, " hid")
}

// netIsSpace is char.IsWhiteSpace for a char of the BMP.
func netIsSpace(r rune) bool { return unicode.IsSpace(r) }

// netTrim is string.Trim(): without white space at both ends.
func netTrim(s string) string { return strings.TrimFunc(s, unicode.IsSpace) }

func netTrimStart(s string) string { return strings.TrimLeftFunc(s, unicode.IsSpace) }

// netIsWord is .NET's \w for one char: a letter, a non-spacing mark, a decimal digit or a connector; a char outside
// the BMP is a surrogate pair in .NET, no word char.
func netIsWord(r rune) bool {
	if r < utf8.RuneSelf {
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_'
	}
	return r <= 0xFFFF && (unicode.IsLetter(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Nd, r) || unicode.Is(unicode.Pc, r))
}

// netIsBoundaryWord is a word char for .NET's \b: \w and the zero-width joiner and non-joiner.
func netIsBoundaryWord(r rune) bool { return netIsWord(r) || r == 0x200C || r == 0x200D }

// netToLower is ToLowerInvariant: the simple lower case of each char, but 'İ' (U+0130) stays.
func netToLower(s string) string {
	return strings.Map(func(r rune) rune {
		if r == 0x130 {
			return r
		}
		return unicode.ToLower(r)
	}, s)
}

// netWords is Regex.Split(s, @"\W+") without the empty parts: the runs of word chars.
func netWords(s string) []string {
	var words []string
	start := -1
	for i, r := range s {
		if netIsWord(r) {
			if start < 0 {
				start = i
			}
		} else if start >= 0 {
			words = append(words, s[start:i])
			start = -1
		}
	}
	if start >= 0 {
		words = append(words, s[start:])
	}
	return words
}

// netWordCount is the number of parts of Regex.Split(s.Trim(), @"\s+") that are not empty.
func netWordCount(s string) int {
	n := 0
	for _, w := range netSpacesPattern.Split(netTrim(s), -1) {
		if w != "" {
			n++
		}
	}
	return n
}

// removeNetSpaces is Regex.Replace(s, @"\s+", "").
func removeNetSpaces(s string) string { return netSpacesPattern.ReplaceAllLiteralString(s, "") }

// sharePattern is (\b|_)(share|sharedaddy)(\b|_), case-insensitive, with .NET's \b.
func sharePattern(s string) bool {
	for from := 0; ; {
		i := indexFold(s[from:], "share")
		if i < 0 {
			return false
		}
		i += from
		from = i + 1
		if i > 0 {
			prev, _ := utf8.DecodeLastRuneInString(s[:i])
			if netIsBoundaryWord(prev) && prev != '_' {
				continue
			}
		}
		if shareEnds(s, i+5) || mdHasPrefixFold(s[i+5:], "daddy") && shareEnds(s, i+10) {
			return true
		}
	}
}

func shareEnds(s string, j int) bool {
	if j >= len(s) {
		return true
	}
	next, _ := utf8.DecodeRuneInString(s[j:])
	return !netIsBoundaryWord(next) || next == '_'
}

var (
	metaPropertyPrefixes = []string{"article", "dc", "dcterm", "og", "twitter"}
	metaPropertyNames    = []string{"author", "creator", "description", "published_time", "title", "site_name", "image", "image:src", "image:url", "image:secure_url"}
)

// metaPropertyMatches is Regex.Matches(property) of
// \s*(article|dc|dcterm|og|twitter)\s*:\s*(author|creator|...|image:secure_url)(?![\w:.-])\s*, case-insensitive:
// a name that ends there, so "og:image" is not the start of "og:image:type". The start is free, as in
// Readability: "og:article:author" gives "article:author".
func metaPropertyMatches(s string) []string {
	var matches []string
	for p := 0; p < len(s); {
		if end, ok := metaPropertyAt(s, p); ok {
			matches = append(matches, s[p:end])
			p = end
			continue
		}
		_, size := utf8.DecodeRuneInString(s[p:])
		p += size
	}
	return matches
}

func metaPropertyAt(s string, p int) (int, bool) {
	q := skipNetSpaces(s, p)
	for _, prefix := range metaPropertyPrefixes {
		if !mdHasPrefixFold(s[q:], prefix) {
			continue
		}
		r := skipNetSpaces(s, q+len(prefix))
		if r >= len(s) || s[r] != ':' {
			continue
		}
		r = skipNetSpaces(s, r+1)
		for _, name := range metaPropertyNames {
			if !mdHasPrefixFold(s[r:], name) {
				continue
			}
			end := r + len(name)
			if end < len(s) {
				if next, _ := utf8.DecodeRuneInString(s[end:]); netIsWord(next) || next == ':' || next == '.' || next == '-' {
					continue
				}
			}
			return skipNetSpaces(s, end), true
		}
	}
	return 0, false
}

func skipNetSpaces(s string, i int) int {
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		if !unicode.IsSpace(r) {
			break
		}
		i += size
	}
	return i
}
