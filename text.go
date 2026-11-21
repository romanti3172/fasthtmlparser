package fasthtmlparser

import (
	"strings"
	"unicode"
	"unicode/utf8"
	"unsafe"
)

// spaceAt reports whether s[i] starts a whitespace character (ASCII or Unicode, as .NET char.IsWhiteSpace) and its size.
func spaceAt(s string, i int) (bool, int) {
	c := s[i]
	if c < utf8.RuneSelf {
		return isSpace(c), 1
	}
	r, size := utf8.DecodeRuneInString(s[i:])
	return unicode.IsSpace(r), size
}

// skipMarkup: s[i] is '<'. Returns the index of the last byte of what is not text there: a comment, a tag,
// or a tag together with invisible content (script, style, ...) up to its end tag. -1: an unterminated tag.
func skipMarkup(s string, i int) int {
	rest := s[i+1:]
	if strings.HasPrefix(rest, "!--") {
		return findCommentEnd(s, i+4)
	}
	closeTag := strings.IndexByte(rest, '>')
	if closeTag < 0 {
		return -1
	}
	tagEnd := i + 1 + closeTag
	if endTag := invisibleContentEnd(rest[:closeTag]); endTag != "" {
		return findRawTextEnd(s, tagEnd+1, endTag) - 1
	}
	return tagEnd
}

// invisibleContentEnd: for the inside of an opening tag, the end tag ("</script") when the element's content
// is never visible text (script, style, noscript, template, noframes, noembed), otherwise "".
func invisibleContentEnd(tag string) string {
	if tag == "" {
		return ""
	}
	if c := tag[0] | 0x20; c != 's' && c != 't' && c != 'n' {
		return ""
	}
	n := 1
	for n < len(tag) && n <= 8 && (tag[n]|0x20) >= 'a' && (tag[n]|0x20) <= 'z' {
		n++
	}
	if n < len(tag) && tag[n] != '/' && !isSpace(tag[n]) {
		return ""
	}
	var end string
	switch name := tag[:n]; {
	case strings.EqualFold(name, "style"):
		end = "</style"
	case strings.EqualFold(name, "script"):
		end = "</script"
	case strings.EqualFold(name, "noembed"):
		end = "</noembed"
	case strings.EqualFold(name, "noscript"):
		end = "</noscript"
	case strings.EqualFold(name, "template"):
		end = "</template"
	case strings.EqualFold(name, "noframes"):
		end = "</noframes"
	default:
		return ""
	}
	if t := strings.TrimRight(tag, " \t\r\n\f\v"); t[len(t)-1] == '/' {
		return "" // <script src="x" />: no content
	}
	return end
}

// separatesWords reports whether the markup at s[i] ('<') is a tag that separates words in the one-line text, as in
// jsoup's text(): <br>, a block element or a table cell, opening or closing (the line-break tags of TextLineBreaks).
// Comments, declarations, inline and unknown tags do not.
func separatesWords(s string, i int) bool {
	start := i + 1
	if start < len(s) && s[start] == '/' {
		start++
	}
	end := start
	for end < len(s) && (s[end] >= 'a' && s[end] <= 'z' || s[end] >= 'A' && s[end] <= 'Z' || s[end] >= '0' && s[end] <= '9') {
		end++
	}
	if end == start {
		return false
	}
	t, ok := lookupTag(s[start:end])
	if !ok {
		return false
	}
	k := lineBreakKinds[t]
	return k == breakLine || k == breakParagraph || k == breakSpace
}

// preTag returns +1 for an opening <pre>, <listing> or <plaintext> at s[i], -1 for a closing one, 0 otherwise:
// their text keeps its whitespace, as in jsoup.
func preTag(s string, i int) int {
	start, sign := i+1, 1
	if start < len(s) && s[start] == '/' {
		start, sign = start+1, -1
	}
	if start >= len(s) || s[start]|0x20 != 'p' && s[start]|0x20 != 'l' {
		return 0
	}
	end := start
	for end < len(s) && s[end]|0x20 >= 'a' && s[end]|0x20 <= 'z' {
		end++
	}
	name := s[start:end]
	if strings.EqualFold(name, "pre") || strings.EqualFold(name, "listing") || strings.EqualFold(name, "plaintext") {
		return sign
	}
	return 0
}

// needsCollapse reports whether trimmed text has whitespace to collapse: a line break, tab or other space than ' ',
// or two spaces in a row.
func needsCollapse(s string) bool {
	for i := 0; i < len(s); {
		c := s[i]
		if c == ' ' {
			if i+1 < len(s) {
				if next, _ := spaceAt(s, i+1); next {
					return true
				}
			}
			i++
			continue
		}
		if c < utf8.RuneSelf {
			if isSpace(c) {
				return true
			}
			i++
			continue
		}
		space, size := spaceAt(s, i)
		if space {
			return true
		}
		i += size
	}
	return false
}

// stripTags removes tags, comments and invisible content, collapses whitespace runs into one ' ' and trims: the visible
// text in one line, as jsoup's text(). <br>, block elements and table cells separate words ("a<br>b", a row of cells:
// "a b"), inline tags do not ("a<b>b</b>": "ab"). Inside <pre> (inPre: the text itself is in one) whitespace is kept.
func stripTags(s string, dst []byte, inPre bool) []byte {
	prevSpace := true // left trim
	preDepth := 0
	if inPre {
		preDepth = 1
	}
	for i := 0; i < len(s); {
		c := s[i]
		if c == '<' && isMarkupStart(s, i) {
			last := skipMarkup(s, i)
			if last < 0 {
				break
			}
			if !inPre {
				preDepth = max(0, preDepth+preTag(s, i))
			}
			// only after a word: next to whitespace the tag changes nothing (and costs no lookup)
			if !prevSpace && separatesWords(s, i) {
				dst = append(dst, ' ')
				prevSpace = true
			}
			i = last + 1
			continue
		}
		if preDepth > 0 {
			if space, size := spaceAt(s, i); space {
				if len(dst) > 0 { // as written, but not at the start
					dst = append(dst, s[i:i+size]...)
				}
				prevSpace = true
				i += size
				continue
			}
		}
		if c < utf8.RuneSelf {
			if isSpace(c) {
				if !prevSpace {
					dst = append(dst, ' ')
					prevSpace = true
				}
			} else {
				dst = append(dst, c)
				prevSpace = false
			}
			i++
			continue
		}
		space, size := spaceAt(s, i)
		if space {
			if !prevSpace {
				dst = append(dst, ' ')
				prevSpace = true
			}
		} else {
			dst = append(dst, s[i:i+size]...)
			prevSpace = false
		}
		i += size
	}
	// Right trim (inside <pre> there may be more than one trailing whitespace char).
	for len(dst) > 0 {
		r, size := utf8.DecodeLastRune(dst)
		if !unicode.IsSpace(r) {
			break
		}
		dst = dst[:len(dst)-size]
	}
	return dst
}

func clearTags(s string) string { return clearTagsIn(s, false) }

func clearTagsIn(s string, inPre bool) string {
	if s == "" {
		return ""
	}
	buf := stripTags(s, make([]byte, 0, len(s)), inPre)
	if len(buf) == 0 {
		return ""
	}
	text := unsafe.String(&buf[0], len(buf)) // buf is not used again
	if strings.IndexByte(text, '&') >= 0 {
		return decodeHTML(text, false)
	}
	return text
}

// isText reports whether the visible text equals expected, comparing on the fly without allocations.
func (n *Node) isText(expected string) bool {
	value := n.Body()
	if value == "" || expected == "" {
		return false
	}
	// <pre> keeps its whitespace in Text(), raw text is as written: compare with Text() itself (rare, the slow way)
	if n.key >= 0 && rawTextEnds[n.key] != "" || n.doc.hasPreTag() && (indexFold(value, "<pre") >= 0 || n.inPre()) {
		return n.Text() == expected
	}
	matched := 0
	prevSpace := true     // left trim
	pendingSpace := false // a collapsed space counts only if more text follows (right trim)

	for i := 0; i < len(value); {
		c := value[i]
		if c == '<' && isMarkupStart(value, i) {
			last := skipMarkup(value, i)
			if last < 0 {
				break
			}
			// <br>, blocks and cells separate words, as in Text()
			if !prevSpace && separatesWords(value, i) {
				pendingSpace = true
				prevSpace = true
			}
			i = last + 1
			continue
		}
		space, size := spaceAt(value, i)
		if space {
			if !prevSpace {
				pendingSpace = true
				prevSpace = true
			}
			i += size
			continue
		}
		if c == '&' {
			// Text with entities must be decoded before comparing: take the full path.
			return n.Text() == expected
		}
		if pendingSpace {
			if matched >= len(expected) || expected[matched] != ' ' {
				return false
			}
			matched++
			pendingSpace = false
		}
		if matched+size > len(expected) || expected[matched:matched+size] != value[i:i+size] {
			return false
		}
		matched += size
		prevSpace = false
		i += size
	}
	return matched == len(expected)
}
