package fasthtmlparser

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// What is written and when: line breaks, the prefixes of lists and quotes, the inline pairs, escaped text.

func (c *mdConverter) writeRepeat(ch byte, count int) {
	for ; count > 0; count-- {
		c.buf = append(c.buf, ch)
	}
}

// ----- the chars around the text, as .NET sees them -----

// A rune outside the BMP is two UTF-16 chars in .NET: the one before or after a run of markers is the surrogate
// next to it, which counts as punctuation for the rules of emphasis and is never a letter or a space.
const (
	mdHighSurrogate = 0xD800
	mdLowSurrogate  = 0xDC00
)

// mdNextChar: the char at text[i] as the first UTF-16 char of its rune; 0 at the end of the text.
func mdNextChar(text string, i int) rune {
	if i >= len(text) {
		return 0
	}
	if text[i] < utf8.RuneSelf {
		return rune(text[i])
	}
	r, _ := utf8.DecodeRuneInString(text[i:])
	if r > 0xFFFF {
		return mdHighSurrogate
	}
	return r
}

// lastChar: the last UTF-16 char of the result; '\n' when it is empty.
func (c *mdConverter) lastChar() rune {
	if len(c.buf) == 0 {
		return '\n'
	}
	if last := c.buf[len(c.buf)-1]; last < utf8.RuneSelf {
		return rune(last)
	}
	r, _ := utf8.DecodeLastRune(c.buf)
	if r > 0xFFFF {
		return mdLowSurrogate
	}
	return r
}

func mdIsSurrogate(r rune) bool { return r >= 0xD800 && r <= 0xDFFF }

// mdIsSpace: char.IsWhiteSpace, and the control chars.
func mdIsSpace(r rune) bool { return r <= ' ' || unicode.IsSpace(r) }

// mdIsPunctuation: a punctuation char for the rules of emphasis: Unicode punctuation and symbols (an emoji is one).
func mdIsPunctuation(r rune) bool {
	return unicode.IsPunct(r) || unicode.IsSymbol(r) || mdIsSurrogate(r)
}

func mdIsLetterOrDigit(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// ----- breaks -----

// breakTo asks for a break before the next content. Nothing is written until that content comes.
func (c *mdConverter) breakTo(level int) {
	// Not between the cells of a table, and not before the first content of a list item: "- " and its text are one line.
	if c.gap || c.markerPending > 0 {
		return
	}

	if c.inHeading {
		// a heading is one line
		if c.headingPending == 0 {
			c.pendingSpace = true
		}
		return
	}

	// "**" and "[…](…)" do not reach over blocks: they end here and start again with the next text
	if level >= mdLine && c.wrapsOpened > 0 {
		c.closeWrappers()
	}

	// <br><br> is a paragraph; where a block starts or ends anyway, a <br> adds nothing
	if level == mdHard && c.brk != mdNone {
		if c.brk == mdHard {
			level = mdBlank
		} else {
			level = c.brk
		}
	}

	if level > c.brk {
		c.brk = level
	}
	if c.prefixCount < c.breakDepth {
		c.breakDepth = c.prefixCount
	}
	c.pendingSpace = false
}

// beginContent: before any content that is not text; next is its first char.
func (c *mdConverter) beginContent(next rune) {
	if c.brk|c.markerPending|c.headingPending|c.wrapsToOpen|c.closeRisk != 0 || c.pendingSpace {
		c.beginContentSlow(next)
	}
}

// beginContentSlow writes what was put off until some content comes: the break, the prefixes, a space, the inline
// pairs. next is the first char of that content.
func (c *mdConverter) beginContentSlow(next rune) {
	if c.brk|c.markerPending|c.headingPending != 0 {
		c.flushBlockStart()
	} else if c.pendingSpace {
		if !c.lineEmpty {
			c.buf = append(c.buf, ' ')
		}
		c.pendingSpace = false
	}

	if c.closeRisk != 0 {
		// "**" after a punctuation char ends the emphasis only before whitespace or punctuation ("right-flanking"):
		// in "**Note:**text" it would stay two asterisks. An empty comment after it is such punctuation.
		if c.closePosition == len(c.buf) && !mdIsSpace(next) && !mdIsPunctuation(next) {
			c.buf = append(c.buf, mdEmptyComment...)
		}
		c.closeRisk = 0
	}

	if c.wrapsToOpen != 0 {
		c.openWrappers(next)
	}
}

// startLine: the same for what is not inline: a rule, a code block, a table row.
func (c *mdConverter) startLine() {
	if c.brk|c.markerPending|c.headingPending != 0 {
		c.flushBlockStart()
	}
	c.pendingSpace = false
}

func (c *mdConverter) flushBlockStart() {
	level := c.brk
	c.brk = mdNone
	c.pendingSpace = false

	if c.cellDepth > 0 {
		// A table cell is one line: a break in it is <br>, and of a list only the markers are left.
		if level != mdNone && !c.lineEmpty {
			c.buf = append(c.buf, "<br>"...)
		}
		c.writeMarkers(c.cellPrefixBase)
		c.lineEmpty = true
		c.breakDepth = int(^uint(0) >> 1)
		return
	}

	if len(c.buf) > 0 {
		switch level {
		case mdHard:
			c.buf = append(c.buf, "  \n"...)
		case mdLine:
			c.buf = append(c.buf, '\n')
		case mdBlank:
			c.buf = append(c.buf, '\n')
			c.writeBlankLine()
			c.buf = append(c.buf, '\n')
		}
	}

	if len(c.buf) == 0 || level != mdNone {
		c.writePrefix()
		c.lineEmpty = true
		c.blockStart = true
	} else {
		c.writeMarkers(0) // no new line (a list in a heading)
	}

	if c.headingPending != 0 {
		c.writeRepeat('#', c.headingPending)
		c.buf = append(c.buf, ' ')
		c.headingPending = 0
		c.headingStart = len(c.buf)
		c.blockStart = false
	}

	c.breakDepth = int(^uint(0) >> 1)
}

// newLine: a line break inside a block that is written as a whole (a code block, a table).
func (c *mdConverter) newLine(blank bool) {
	c.buf = append(c.buf, '\n')
	start := len(c.buf)
	c.writePrefix()
	if blank {
		for len(c.buf) > start && c.buf[len(c.buf)-1] == ' ' {
			c.buf = c.buf[:len(c.buf)-1]
		}
	}
}

// escapeHeadingEnd: "## C #" would lose its "#": a run of '#' at the end, after a space, closes the heading.
func (c *mdConverter) escapeHeadingEnd() {
	last := len(c.buf) - 1
	if last < c.headingStart || c.buf[last] != '#' {
		return
	}

	run := last
	for run > c.headingStart && c.buf[run-1] == '#' {
		run--
	}
	if run > c.headingStart && c.buf[run-1] != ' ' {
		return
	}

	c.buf = append(c.buf, 0)
	copy(c.buf[run+1:], c.buf[run:len(c.buf)-1])
	c.buf[run] = '\\'
}

// ----- prefixes: what every line of a list item or of a quote starts with -----

// canIndent reports whether one more prefix of that width (2 for a quote) may be put before the lines.
func (c *mdConverter) canIndent(width int) bool {
	return c.prefixCount < mdMaxPrefixDepth && c.prefixWidth+width <= mdMaxPrefixWidth
}

func (c *mdConverter) pushPrefix(width, marker int, other bool) {
	c.prefixes[c.prefixCount] = mdPrefix{width: width, marker: marker, other: other}
	c.prefixCount++
	if width == 0 {
		c.prefixWidth += 2
	} else {
		c.prefixWidth += width
	}
	if marker != 0 {
		c.markerPending++
	}
}

// popPrefix returns false when the marker was never written: the item had no content.
func (c *mdConverter) popPrefix() bool {
	c.prefixCount--
	prefix := &c.prefixes[c.prefixCount]
	if prefix.width == 0 {
		c.prefixWidth -= 2
	} else {
		c.prefixWidth -= prefix.width
	}
	if prefix.marker == 0 {
		return true
	}
	c.markerPending--
	return false
}

func (c *mdConverter) writePrefix() {
	for p := 0; p < c.prefixCount; p++ {
		prefix := &c.prefixes[p]
		switch {
		case prefix.marker != 0:
			c.writeMarker(prefix)
		case prefix.width == 0:
			c.buf = append(c.buf, "> "...)
		default:
			c.writeRepeat(' ', prefix.width)
		}
	}
}

func (c *mdConverter) writeMarkers(from int) {
	for p := from; p < c.prefixCount; p++ {
		if prefix := &c.prefixes[p]; prefix.marker != 0 {
			c.writeMarker(prefix)
		}
	}
}

func (c *mdConverter) writeMarker(prefix *mdPrefix) {
	switch prefix.marker {
	case mdMarkerBullet:
		if prefix.other {
			c.buf = append(c.buf, "* "...)
		} else {
			c.buf = append(c.buf, "- "...)
		}
	case mdMarkerDefinition:
		c.buf = append(c.buf, ": "...)
	default:
		c.buf = strconv.AppendInt(c.buf, int64(prefix.marker-mdMarkerNumber), 10)
		if prefix.other {
			c.buf = append(c.buf, ") "...)
		} else {
			c.buf = append(c.buf, ". "...)
		}
	}

	prefix.marker = 0
	c.markerPending--
}

// writeBlankLine: the blank line between two blocks: a quote goes on over it (">"), an indent is not needed.
func (c *mdConverter) writeBlankLine() {
	depth := min(c.breakDepth, c.prefixCount)
	start := len(c.buf)
	for p := 0; p < depth; p++ {
		if c.prefixes[p].width == 0 {
			c.buf = append(c.buf, "> "...)
		} else {
			c.writeRepeat(' ', c.prefixes[p].width)
		}
	}
	for len(c.buf) > start && c.buf[len(c.buf)-1] == ' ' {
		c.buf = c.buf[:len(c.buf)-1]
	}
}

// ----- inline pairs: ** * ~~ <sub> <sup> " and links -----

func mdBit(kind mdKind) int { return 1 << (kind - mdStrong) }

func (c *mdConverter) activate(kind mdKind) bool {
	bit := mdBit(kind)
	if c.active&bit != 0 {
		return false
	}

	c.active |= bit
	c.wraps[c.wrapCount] = mdWrapper{kind: kind}
	c.wrapCount++
	c.wrapsToOpen++
	return true
}

func (c *mdConverter) deactivate(kind mdKind) {
	c.wrapCount--
	opened := c.wraps[c.wrapCount].opened
	c.active &^= mdBit(kind)

	if opened {
		c.wrapsOpened--
		c.writeClose(kind) // right after the last text: a space seen since then goes after it
	} else {
		c.wrapsToOpen--
	}
}

// openWrappers starts the pairs that are not written yet; next is the first char of the content after them.
func (c *mdConverter) openWrappers(next rune) {
	inRun := false // the last thing written is "*" or "**" of this call: the next one goes on the same run

	for w := 0; w < c.wrapCount; w++ {
		wrapper := &c.wraps[w]
		if wrapper.opened {
			continue
		}

		wrapper.opened = true
		c.wrapsOpened++

		kind := wrapper.kind
		if kind != mdStrong && kind != mdEm && kind != mdDel {
			c.writeOpen(kind)
			inRun = false
			continue
		}

		marker := "~~"
		switch kind {
		case mdStrong:
			marker = "**"
		case mdEm:
			marker = "*"
		}
		star := kind != mdDel
		if star && inRun {
			c.buf = append(c.buf, marker...)
			continue
		}

		// the char after the run of markers that starts here: "**" and "*" in a row are one run
		after := w + 1
		if star {
			for after < c.wrapCount && (c.wraps[after].kind == mdStrong || c.wraps[after].kind == mdEm) {
				after++
			}
		}

		afterChar := next
		if after < c.wrapCount {
			afterChar = mdFirstChar(c.wraps[after].kind)
		}
		inRun = c.openPair(kind, marker, afterChar) && star
	}

	c.wrapsToOpen = 0
}

// mdFirstChar: the first char of what starts a pair.
func mdFirstChar(kind mdKind) rune {
	switch kind {
	case mdStrong, mdEm:
		return '*'
	case mdDel:
		return '~'
	case mdQuote:
		return '"'
	case mdLink:
		return '['
	}
	return '<'
}

func (c *mdConverter) closeWrappers() {
	for w := c.wrapCount - 1; w >= 0; w-- {
		wrapper := &c.wraps[w]
		if !wrapper.opened {
			continue
		}

		wrapper.opened = false
		c.wrapsToOpen++
		c.writeClose(wrapper.kind)
	}
	c.wrapsOpened = 0
}

func (c *mdConverter) writeOpen(kind mdKind) {
	switch kind {
	case mdSub:
		c.buf = append(c.buf, "<sub>"...)
	case mdSup:
		c.buf = append(c.buf, "<sup>"...)
	case mdQuote:
		c.buf = append(c.buf, '"')
	default: // a link
		// "Look!" right before a link would make an image of it
		if len(c.buf) > 0 && c.buf[len(c.buf)-1] == '!' {
			c.buf[len(c.buf)-1] = '\\'
			c.buf = append(c.buf, '!')
		}
		c.buf = append(c.buf, '[')
		c.linkDepth++
	}
}

func (c *mdConverter) writeClose(kind mdKind) {
	switch kind {
	case mdStrong:
		c.closePair(kind, "**")
	case mdEm:
		c.closePair(kind, "*")
	case mdDel:
		c.closePair(kind, "~~")
	case mdSub:
		c.buf = append(c.buf, "</sub>"...)
	case mdSup:
		c.buf = append(c.buf, "</sup>"...)
	case mdQuote:
		c.buf = append(c.buf, '"')
	default: // a link
		c.linkDepth--
		c.buf = append(c.buf, "]("...)
		c.writeURL(c.linkPrefix, c.linkURL)
		if c.titleLength > 0 {
			c.writeTitle(c.src[c.titleStart : c.titleStart+c.titleLength])
		}
		c.buf = append(c.buf, ')')
	}
}

// openPair starts "**", "*" or "~~"; after is the char that follows the run of markers it starts.
// Returns false when nothing is written: the pair goes on from the same one that has just ended.
func (c *mdConverter) openPair(kind mdKind, marker string, after rune) bool {
	// <b>a</b><b>b</b>: "**a****b**" is not read as two bold words; the two are written as one, "**ab**"
	if c.lastClose == kind && c.lastClosePosition == len(c.buf)-len(marker) {
		c.buf = c.buf[:len(c.buf)-len(marker)]
		c.lastClose = mdInline
		return false
	}

	// "**" before a punctuation char starts emphasis only after whitespace or punctuation ("left-flanking"):
	// in "text**(x)**" it would stay two asterisks. An empty comment before it is such punctuation.
	if !c.lineEmpty && len(c.buf) > 0 && mdIsPunctuation(after) {
		before := c.lastChar()
		if !mdIsSpace(before) && !unicode.IsPunct(before) && !unicode.IsSymbol(before) {
			c.buf = append(c.buf, mdEmptyComment...)
		}
	}

	c.buf = append(c.buf, marker...)
	return true
}

func (c *mdConverter) closePair(kind mdKind, marker string) {
	// What decides whether the run of markers this one is part of ends the emphasis is the char before the run.
	sameRun := c.closePosition == len(c.buf) && c.closeMarker == marker[0]
	var risk bool
	if sameRun {
		risk = c.closeRisk != 0
	} else {
		risk = len(c.buf) > 0 && mdIsPunctuation(c.lastChar())
	}

	c.lastClose = kind
	c.lastClosePosition = len(c.buf)
	c.buf = append(c.buf, marker...)

	c.closePosition = len(c.buf)
	c.closeMarker = marker[0]
	c.closeRisk = 0
	if risk {
		c.closeRisk = 1
	}
}

// writeURL writes the address of a link, prefix and url in a row: without spaces, and with parentheses only when
// they pair up.
func (c *mdConverter) writeURL(prefix, url string) {
	// the parentheses of the whole address
	open := 0
	if strings.ContainsAny(prefix, "()") {
		open = mdCountParentheses(prefix, open)
	}
	if open >= 0 {
		open = mdCountParentheses(url, open)
	}
	paired := open == 0

	c.writeURLPart(prefix, paired)
	c.writeURLPart(url, paired)
}

// mdCountParentheses returns how many "(" are open after url; -1 when a ")" has none.
func mdCountParentheses(url string, open int) int {
	for i := 0; i < len(url); i++ {
		switch url[i] {
		case '(':
			open++
		case ')':
			open--
			if open < 0 {
				return -1
			}
		}
	}
	return open
}

func (c *mdConverter) writeURLPart(url string, paired bool) {
	buf := c.buf
	for i := 0; i < len(url); i++ {
		ch := url[i]
		switch {
		case ch == ' ':
			buf = append(buf, "%20"...)
		case ch == '<':
			buf = append(buf, "%3C"...)
		case ch == '>':
			buf = append(buf, "%3E"...)
		case ch == '\\':
			buf = append(buf, "%5C"...)
		case ch == '(' && !paired:
			buf = append(buf, "%28"...)
		case ch == ')' && !paired:
			buf = append(buf, "%29"...)
		case ch > ' ':
			buf = append(buf, ch) // tabs and line breaks are not part of an address
		}
	}
	c.buf = buf
}

// writeTitle: the title of a link or of an image: ` "title"` after its address.
func (c *mdConverter) writeTitle(raw string) {
	title := mdTrimSpace(mdDecoded(raw))
	if title == "" {
		return
	}

	buf := append(c.buf, ' ', '"')
	for i := 0; i < len(title); i++ {
		ch := title[i]
		if ch == '"' || ch == '\\' {
			buf = append(buf, '\\')
		}
		if ch < ' ' {
			ch = ' ' // one line
		}
		buf = append(buf, ch)
	}
	c.buf = append(buf, '"')
}

// ----- text -----

// The chars that may need a backslash wherever they stand. '#', '-', '+', '>', '=' and digits only start
// something at the start of a block: see blockStartEscape.
var mdSpecial = func() (special [128]bool) {
	for _, ch := range []byte("\\`*_[]<&|~") {
		special[ch] = true
	}
	return
}()

// mdIndentRun returns the index of the first byte of s that is not ' ', '\n', '\t' or '\r', or -1.
func mdIndentRun(s string) int {
	for i := 0; i < len(s); i++ {
		if ch := s[i]; ch != ' ' && ch != '\n' && ch != '\t' && ch != '\r' {
			return i
		}
	}
	return -1
}

// writeText writes text (no markup, references decoded): whitespace collapsed to single spaces, and a backslash
// before every char that Markdown would read as its own where it stands. Chars that are safe there are left alone:
// "snake_case", "a * b", "2 < 3", "AT&T", "[1]".
func (c *mdConverter) writeText(text string) {
	for i := 0; i < len(text); i++ {
		ch := text[i]
		size := 1
		r := rune(ch)
		if ch >= utf8.RuneSelf {
			r, size = utf8.DecodeRuneInString(text[i:])
		}

		if ch <= ' ' || ch >= utf8.RuneSelf && unicode.IsSpace(r) {
			c.pendingSpace = true

			// The indent of the source (a line break and a run of spaces between two tags) is passed over at once;
			// a single space between two words is not worth the call.
			next := i + size
			if next < len(text) && text[next] <= ' ' {
				run := mdIndentRun(text[next:])
				if run < 0 {
					return
				}
				i = next + run - 1
			} else {
				i += size - 1
			}
			continue
		}

		if c.brk|c.markerPending|c.headingPending|c.wrapsToOpen|c.closeRisk != 0 {
			first := r
			if r > 0xFFFF {
				first = mdHighSurrogate
			}
			c.beginContentSlow(first)
		} else if c.pendingSpace {
			if !c.lineEmpty {
				c.buf = append(c.buf, ' ')
			}
			c.pendingSpace = false
		}

		if ch < utf8.RuneSelf {
			if c.blockStart {
				if last := c.blockStartEscape(text, i); last >= 0 {
					i = last
					c.lineEmpty = false
					c.blockStart = false
					continue
				}
			}

			// "[text]" is plain text until "(", "[" or ":" comes right after it
			if c.bracket == len(c.buf)-1 && (ch == '(' || ch == '[' || ch == ':') {
				c.buf[len(c.buf)-1] = '\\'
				c.buf = append(c.buf, ']')
			}

			if mdSpecial[ch] {
				c.escape(text, i, ch)
				c.lineEmpty = false
				c.blockStart = false
				continue
			}
			c.buf = append(c.buf, ch)
		} else {
			c.buf = append(c.buf, text[i:i+size]...)
			i += size - 1
		}
		c.lineEmpty = false
		c.blockStart = false
	}
}

// escape writes one of the special chars, with a backslash where it would not be plain text.
func (c *mdConverter) escape(text string, i int, ch byte) {
	next := mdNextChar(text, i+1) // 0: not known, the text goes on in another tag
	previous := c.lastChar()
	var escape bool

	switch ch {
	case '\\':
		// a backslash is plain text unless it stands before something it could escape
		escape = next == 0 || next < 128 && (unicode.IsPunct(next) || unicode.IsSymbol(next))
	case '*':
		// emphasis needs a "*" that touches a word: "2 * 3" is plain text
		escape = c.lineEmpty || previous != ' ' || next == 0 || !mdIsSpace(next)
	case '_':
		// inside a word "_" is plain text: snake_case
		escape = !mdIsLetterOrDigit(previous) || !mdIsLetterOrDigit(next)
	case '[':
		// in a list item "[ ]" and "[x]" would be read as the checkbox of a task
		escape = c.linkDepth > 0 || c.prefixCount > 0 && mdIsTaskBox(text, i)
	case ']':
		escape = c.linkDepth > 0
		if !escape {
			c.bracket = len(c.buf)
		}
	case '<':
		// a tag or an autolink: "2 < 3" is plain text
		escape = next == 0 || next < 128 && (next|0x20 >= 'a' && next|0x20 <= 'z') || next == '/' || next == '!' || next == '?'
	case '&':
		escape = mdIsReference(text, i)
	case '|':
		escape = c.cellDepth > 0
	case '~':
		// strikethrough is "~~": "~5 minutes" is plain text
		escape = next == '~' || previous == '~'
	default: // '`'
		escape = true
	}

	if escape {
		c.buf = append(c.buf, '\\')
	}
	c.buf = append(c.buf, ch)
}

// blockStartEscape: the first char of a block: what would start a heading, a list, a quote, a rule or a table there
// gets a backslash. Returns the index of the last char written when more than the backslash was written, otherwise -1.
func (c *mdConverter) blockStartEscape(text string, i int) int {
	ch := text[i]
	atEnd := i+1 >= len(text)

	switch {
	case ch == '#':
		// "# heading": up to six '#' and a space
		end := i + 1
		for end < len(text) && text[end] == '#' {
			end++
		}
		if end-i <= 6 && (end == len(text) || mdSpaceAt(text, end)) {
			c.buf = append(c.buf, '\\')
		}

	case ch == '>':
		c.buf = append(c.buf, '\\')

	case ch == '+':
		if atEnd || mdSpaceAt(text, i+1) {
			c.buf = append(c.buf, '\\')
		}

	case ch == '-':
		if atEnd || mdSpaceAt(text, i+1) || mdIsRuleLine(text, i) {
			c.buf = append(c.buf, '\\')
		}

	case ch == '=' || ch == '|' || ch == ':':
		if mdIsRuleLine(text, i) {
			c.buf = append(c.buf, '\\')
		}

	case ch >= '0' && ch <= '9':
		// "1. item", "1) item": up to nine digits
		end := i + 1
		for end < len(text) && end-i < 9 && text[end] >= '0' && text[end] <= '9' {
			end++
		}
		if end < len(text) && (text[end] == '.' || text[end] == ')') && (end+1 == len(text) || mdSpaceAt(text, end+1)) {
			c.buf = append(c.buf, text[i:end]...)
			c.buf = append(c.buf, '\\', text[end])
			return end
		}
	}
	return -1
}

// mdSpaceAt reports whether the char at text[i] is whitespace (char.IsWhiteSpace or a control char).
func mdSpaceAt(text string, i int) bool {
	if text[i] <= ' ' {
		return true
	}
	space, _ := spaceAt(text, i)
	return space
}

// mdIsRuleLine reports whether the text from i on has only what a rule ("---"), a heading underline ("===")
// or the second line of a table ("--- | ---") is made of.
func mdIsRuleLine(text string, i int) bool {
	for ; i < len(text); i++ {
		switch text[i] {
		case '-', '=', '_', '*', '|', ':', ' ', '\t':
		default:
			return false
		}
	}
	return true
}

// mdIsTaskBox reports whether the '[' at i starts "[ ]" or "[x]".
func mdIsTaskBox(text string, i int) bool {
	end := i + 1
	if end < len(text) && (text[end] == 'x' || text[end] == 'X') {
		end++
	} else {
		for end < len(text) {
			if text[end] <= ' ' {
				end++
				continue
			}
			space, size := spaceAt(text, end)
			if !space {
				break
			}
			end += size // written as one space
		}
		if end == i+1 {
			return false
		}
	}
	return end < len(text) && text[end] == ']'
}

// mdIsReference reports whether the '&' at i starts what looks like a character reference: "&copy;", "&#169;".
func mdIsReference(text string, i int) bool {
	start := i + 1
	if start < len(text) && text[start] == '#' {
		start++
	}

	end := start
	for end < len(text) && end-start < 32 && mdIsASCIILetterOrDigit(text[end]) {
		end++
	}
	return end > start && end < len(text) && text[end] == ';'
}
