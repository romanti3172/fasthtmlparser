package fasthtmlparser

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Sanitize returns the document made safe to put in a page (comments, posts, e-mails, scraped content): only the
// allowed tags, attributes, URL schemes and CSS properties are kept, see SanitizeOptions.
//
//   - The result is written anew, never copied: kept tags by their lower-case names with their kept attributes in
//     double quotes, text and attribute values decoded and escaped, every opened element closed. Comments, end tags
//     without a start and broken markup give nothing.
//   - Scripts, event handlers (on*), javascript: and other URLs with a scheme that is not allowed, CSS with url()
//     or expression(), svg, math, style, template and the other tags whose content a browser does not read as HTML
//     are never written.
//   - A tag that is not allowed is left out and its text stays; script, style, forms controls, frames, media and
//     the like are left out with their content (SanitizeOptions.RemovedWithContent).
//   - With a page URL (ParseWithURL) relative links and images are made absolute.
//
// One pass over the tags as the parser recorded them; the time grows linearly with the size of the HTML.
// "" for a nil document.
func (d *Document) Sanitize() string { return d.SanitizeWith(nil) }

// SanitizeWith is Sanitize with options; nil options are the defaults.
func (d *Document) SanitizeWith(options *SanitizeOptions) string {
	if d == nil {
		return ""
	}
	// A page that starts with "<?xml" is parsed as XML, without the rules by which HTML closes tags (a <p> before
	// a <div>). A browser reads the result as HTML, and there "<?xml ...>" is a comment: so is "<!xml ...>", which
	// keeps the parser in HTML.
	src := d.source
	start := 0
	for start < len(src) {
		r, size := utf8.DecodeRuneInString(src[start:])
		if !unicode.IsSpace(r) && r != 0xFEFF {
			break
		}
		start += size
	}
	if hasPrefixFold(src[start:], "<?xml") {
		html := src[:start+1] + "!" + src[start+2:]
		if d.url != "" {
			return ParseWithURL(html, d.url).SanitizeWith(options)
		}
		return Parse(html).SanitizeWith(options)
	}

	w := newSanitizer(d, policyOf(options), len(src))
	w.write(0, 0, math.MaxInt)
	return string(w.buf)
}

// Sanitize returns the tag with its content, sanitized (see Document.Sanitize). The tag itself is kept only when
// it is allowed (a body gives its content). "" for a nil tag.
func (n *Node) Sanitize() string { return n.SanitizeWith(nil) }

// SanitizeWith is Sanitize with options; nil options are the defaults.
func (n *Node) SanitizeWith(options *SanitizeOptions) string {
	if n == nil {
		return ""
	}
	w := newSanitizer(n.doc, policyOf(options), int(n.end-n.start)+1)
	w.write(int(n.index), int(n.start), int(n.end))
	return string(w.buf)
}

// SanitizeHTML returns untrusted HTML made safe to put in a page; see Document.Sanitize. To make relative links
// absolute, parse with the page URL and sanitize the document: ParseWithURL(html, url).Sanitize().
func SanitizeHTML(html string) string { return SanitizeHTMLWith(html, nil) }

// SanitizeHTMLWith is SanitizeHTML with options; nil options are the defaults.
func SanitizeHTMLWith(html string, options *SanitizeOptions) string {
	if html == "" {
		return ""
	}
	return Parse(html).SanitizeWith(options)
}

// ----- the writer -----

// sanitizer writes the allowed part of a document anew, in one pass over the tag list.
//
// Nothing of the input is copied as it is: a kept tag is written by its lower-case name with its kept attributes
// in double quotes (their values decoded, checked and escaped), every text is decoded and escaped, comments and
// what is left of markup in the text (end tags, a tag cut off) are dropped, and every element that is opened is
// closed where the parser ended it. A browser therefore reads the result as it was written, whatever the parser
// made of the input: the result has only allowed tags, and no text in it can start markup.
type sanitizer struct {
	doc    *Document
	src    string
	nodes  []Node
	policy *sanitizePolicy
	buf    []byte

	frames     []sanitizeFrame
	openTables int             // written <table> elements that are open: the parts of a table are kept only in one
	openByKey  [tagCount]int32 // per Tag, the written elements that are open and not ended early
}

type sanitizeFrame struct {
	end, innerEnd int
	key           int
	name          string
	closed        bool // its end tag is already written: a tag the browser ends there was written inside it
}

// How many open elements endImplied looks through for the one to end. The parser nests at most 512 deep; the
// bound keeps markup nested deeper than that, or open elements that are not nested (thousands of unclosed
// <font>), from making the pass quadratic.
const maxImpliedScan = 1024

func newSanitizer(doc *Document, policy *sanitizePolicy, capacity int) *sanitizer {
	return &sanitizer{
		doc:    doc,
		src:    doc.source,
		nodes:  doc.nodes,
		policy: policy,
		buf:    make([]byte, 0, min(max(capacity, 256), 1<<20)),
		frames: make([]sanitizeFrame, 0, 32),
	}
}

// write writes src[start..end]: first is the first tag that starts in it.
func (w *sanitizer) write(first, start, end int) { w.writeParts(first, start, end, nil, nil) }

// writeParts is write for the article extractor: the tags marked in excluded are left out with their content; a
// kept tag with a key in renames (Tag + 1; 0: none) is written by that name.
func (w *sanitizer) writeParts(first, start, end int, excluded []bool, renames []int16) {
	nodes := w.nodes
	count := len(nodes)
	if end >= len(w.src) {
		end = len(w.src) - 1
	}
	if start > end {
		return
	}

	baseFrames := len(w.frames)
	pos := start

	for i := first; i < count; i++ {
		node := &nodes[i]
		tagStart := int(node.start)
		if tagStart > end {
			break
		}

		for len(w.frames) > baseFrames && w.frames[len(w.frames)-1].end < tagStart {
			pos = w.close(pos)
		}
		w.text(pos, tagStart)

		container := node.innerStart > 0 && node.innerEnd > 0
		if container {
			pos = int(node.innerStart)
		} else {
			pos = int(node.end) + 1
		}

		key := int(node.key)
		var skip bool
		switch {
		case excluded != nil && excluded[i] || !isElement(node):
			skip = true
		case w.allows(node, key) && (w.openTables > 0 || !isTablePart(key)):
			var name string
			nameKey := key
			switch {
			case renames != nil && renames[i] != 0:
				name = tagNames[renames[i]-1]
				if key >= 0 {
					nameKey = int(renames[i] - 1)
				}
			case key >= 0:
				name = tagNames[key]
			default:
				name = node.customName()
			}
			w.endImplied(nameKey, baseFrames)
			w.openTag(name, key, node)

			switch {
			case key >= 0 && voidTags[key]:
				skip = true // nothing is written inside a void element
			case container:
				w.push(int(node.end), int(node.innerEnd), name, nameKey)
				if nameKey == int(TagTable) {
					w.openTables++
				}
			default:
				// not closed and with no content (<p> at the end of the page, <div/>): closed right away
				w.endTag(name)
				skip = true
			}
		default:
			// left out; its content stays unless it is one of the tags removed with it
			if key >= 0 {
				skip = w.policy.removed[key]
			} else {
				skip = setHas(w.policy.removedTags, node.customName())
			}
		}

		if skip {
			nodeEnd := node.end
			pos = max(pos, int(nodeEnd)+1)
			for i+1 < count && nodes[i+1].start <= nodeEnd {
				i++
			}
		}
	}

	for len(w.frames) > baseFrames {
		pos = w.close(pos)
	}
	w.text(pos, end+1)
}

func (w *sanitizer) allows(node *Node, key int) bool {
	if key >= 0 {
		return w.policy.allowed[key]
	}
	return w.policy.allowsCustom(node.customName())
}

// isTablePart: outside a table a browser drops these tags (and keeps their text), so they are written only inside
// a table that is written.
func isTablePart(key int) bool {
	switch Tag(key) {
	case TagTr, TagTd, TagTh, TagTbody, TagThead, TagTfoot, TagCaption, TagCol, TagColgroup:
		return key >= 0
	}
	return false
}

// endImplied writes the end tags that a browser puts before a tag of key: a block ends an open <p>, an <li> the
// open <li>, with the elements inside them. The parser ended them already, unless a tag between them that stops
// the rule (a <td> out of a table, a <button>) is left out of the result: then they are ended here, as a browser
// that reads the result will end them.
func (w *sanitizer) endImplied(key, baseFrames int) {
	if key < 0 {
		return
	}
	if closesP[key] && pRule.anyOpen(w.openByKey[:]) {
		w.endImpliedBy(pRule, baseFrames)
	}
	if rule := impliedEndRules[key]; rule != nil && rule.anyOpen(w.openByKey[:]) {
		w.endImpliedBy(rule, baseFrames)
	}
}

func (w *sanitizer) endImpliedBy(rule *impliedEndRule, baseFrames int) {
	last := max(baseFrames, len(w.frames)-maxImpliedScan)
	for j := len(w.frames) - 1; j >= last; j-- {
		frame := &w.frames[j]
		if frame.closed || frame.key < 0 {
			continue
		}
		if rule.targets[frame.key] {
			for k := len(w.frames) - 1; k >= j; k-- {
				inner := &w.frames[k]
				if inner.closed {
					continue
				}
				inner.closed = true
				w.forget(inner.key)
				w.endTag(inner.name)
			}
			return
		}
		if rule.stops[frame.key] {
			return
		}
	}
}

func (w *sanitizer) push(end, innerEnd int, name string, key int) {
	w.frames = append(w.frames, sanitizeFrame{end: end, innerEnd: innerEnd, name: name, key: key})
	if key >= 0 {
		w.openByKey[key]++
	}
}

// forget: an element of key is no longer open.
func (w *sanitizer) forget(key int) {
	if key >= 0 {
		w.openByKey[key]--
	}
	if key == int(TagTable) {
		w.openTables--
	}
}

func (w *sanitizer) close(pos int) int {
	frame := w.frames[len(w.frames)-1]
	w.frames = w.frames[:len(w.frames)-1]
	w.text(pos, frame.innerEnd+1)
	if !frame.closed {
		w.forget(frame.key)
		w.endTag(frame.name)
	}
	return max(pos, frame.end+1)
}

func (w *sanitizer) endTag(name string) {
	w.buf = append(w.buf, "</"...)
	w.buf = append(w.buf, name...)
	w.buf = append(w.buf, '>')
}

// ----- text -----

// textSpecial: the bytes text writes otherwise: '<', '&', '>', CR and the first byte of U+00A0.
var textSpecial = [256]bool{'<': true, '&': true, '>': true, '\r': true, 0xC2: true}

// text writes src[from:to] as text: what is left of markup in it (end tags, a tag the parser did not record, a
// tag cut off at the end) is dropped, character references are decoded, and '&', '<', '>' and U+00A0 are written
// as references.
func (w *sanitizer) text(from, to int) {
	if to > len(w.src) {
		to = len(w.src)
	}
	if to <= from {
		return
	}
	t := w.src[from:to]

	i := 0
	for i < len(t) {
		j := i
		for j < len(t) && !textSpecial[t[j]] {
			j++
		}
		w.buf = append(w.buf, t[i:j]...)
		if j == len(t) {
			return
		}
		i = j

		switch t[i] {
		case '<':
			if isMarkupStart(t, i) {
				gt := strings.IndexByte(t[i+1:], '>')
				if gt < 0 {
					return // an unfinished tag: the rest is markup
				}
				i += gt + 2
				continue
			}
			w.buf = append(w.buf, "&lt;"...)
		case '&':
			if consumed, value := decodeReference(t[i+1:]); consumed > 0 {
				w.appendEscaped(value)
				i += consumed + 1
				continue
			}
			w.buf = append(w.buf, "&amp;"...)
		case '>':
			w.buf = append(w.buf, "&gt;"...)
		case '\r':
			// a browser reads CR LF and a lone CR as LF
			if i+1 >= len(t) || t[i+1] != '\n' {
				w.buf = append(w.buf, '\n')
			}
		default: // 0xC2
			if i+1 < len(t) && t[i+1] == 0xA0 {
				w.buf = append(w.buf, "&nbsp;"...)
				i += 2
				continue
			}
			w.buf = append(w.buf, t[i])
		}
		i++
	}
}

// appendEscaped writes text with '&', '<', '>', '"' and U+00A0 as references, and NUL as U+FFFD.
func (w *sanitizer) appendEscaped(s string) {
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '&':
			w.buf = append(w.buf, "&amp;"...)
		case '<':
			w.buf = append(w.buf, "&lt;"...)
		case '>':
			w.buf = append(w.buf, "&gt;"...)
		case '"':
			w.buf = append(w.buf, "&quot;"...)
		case 0:
			w.buf = append(w.buf, "�"...)
		case 0xC2:
			if i+1 < len(s) && s[i+1] == 0xA0 {
				w.buf = append(w.buf, "&nbsp;"...)
				i++
			} else {
				w.buf = append(w.buf, c)
			}
		default:
			w.buf = append(w.buf, c)
		}
	}
}

// ----- tags and attributes -----

func (w *sanitizer) openTag(name string, key int, node *Node) {
	w.buf = append(w.buf, '<')
	w.buf = append(w.buf, name...)

	scanner := attributeScanner(node)
	isLink := key == int(TagA)
	isImage := key == int(TagImg)
	hasHref := false
	p := w.policy

	// The names written, to write each one once: a browser keeps the first of the same name.
	var written [32]string
	writtenCount := 0

	lazySource, lazy := "", false
	if isImage && p.lazyImages {
		lazySource, lazy = w.lazySource(node)
	}

	for {
		nameStart, nameLen, valueStart, valueLen, ok := scanner.next()
		if !ok {
			break
		}
		rawName := w.src[nameStart : nameStart+nameLen]
		if !isAttributeName(rawName) {
			continue
		}
		if len(rawName) >= 2 && rawName[0]|0x20 == 'o' && rawName[1]|0x20 == 'n' {
			continue // event handlers
		}
		if strings.EqualFold(rawName, "srcdoc") {
			continue
		}
		if isLink && p.linkRel != "" && strings.EqualFold(rawName, "rel") {
			continue
		}
		data := len(rawName) > 5 && hasPrefixFold(rawName, "data-")
		if (!data || !p.dataAttributes) && !setHas(p.attributes, rawName) {
			continue
		}
		if seen(rawName, written[:writtenCount]) {
			continue
		}

		hasValue := valueStart >= 0
		var rawValue, value string
		if hasValue {
			rawValue = w.src[valueStart : valueStart+valueLen]
		}
		switch {
		case lazy && isImage && mdEqualFold(rawName, "src"):
			var ok bool
			if value, ok = w.checkURL(lazySource, true); !ok {
				continue
			}
			hasValue = true
		case strings.EqualFold(rawName, "style"):
			if !hasValue {
				continue
			}
			value = w.sanitizeStyle(decodeHTML(rawValue, true))
			if value == "" {
				continue
			}
		case setHas(p.urlAttributes, rawName):
			if !hasValue {
				continue
			}
			var ok bool
			if strings.EqualFold(rawName, "srcset") {
				value, ok = w.checkSrcset(decodeHTML(rawValue, true))
			} else {
				value, ok = w.checkURL(decodeHTML(rawValue, true), isImage && strings.EqualFold(rawName, "src"))
			}
			if !ok {
				continue
			}
			if isLink && strings.EqualFold(rawName, "href") {
				hasHref = true
			}
		default:
			if hasValue {
				value = decodeHTML(rawValue, true)
			}
		}

		if writtenCount < len(written) {
			written[writtenCount] = rawName
			writtenCount++
		}
		w.writeAttribute(rawName, value, hasValue)
	}

	if lazy && !seen("src", written[:writtenCount]) {
		if value, ok := w.checkURL(lazySource, true); ok {
			w.writeAttribute("src", value, true)
		}
	}

	if isLink && hasHref && p.linkRel != "" {
		w.writeAttribute("rel", p.linkRel, true)
	}
	w.buf = append(w.buf, '>')
}

// lazySource returns the address of a lazy image (data-src, data-original, ...) when its src is missing or a
// placeholder (a data: URL, a "blank" or "loading" picture); false when the image has its own.
func (w *sanitizer) lazySource(node *Node) (string, bool) {
	scanner := attributeScanner(node)
	src, lazy := "", ""
	hasSrc, hasLazy := false, false
	for {
		nameStart, nameLen, valueStart, valueLen, ok := scanner.next()
		if !ok {
			break
		}
		if valueStart < 0 || valueLen == 0 {
			continue
		}
		name := w.src[nameStart : nameStart+nameLen]
		value := w.src[valueStart : valueStart+valueLen]
		switch {
		case mdEqualFold(name, "src"):
			if !hasSrc {
				src, hasSrc = decodeHTML(value, true), true
			}
		case !hasLazy && (mdEqualFold(name, "data-src") || mdEqualFold(name, "data-original") ||
			mdEqualFold(name, "data-lazy-src") || mdEqualFold(name, "data-lazy") || mdEqualFold(name, "data-url") ||
			mdEqualFold(name, "data-hi-res-src")):
			decoded := mdTrimSpace(decodeHTML(value, true))
			if decoded != "" && !mdHasPrefixFold(decoded, "data:") {
				lazy, hasLazy = decoded, true
			}
		}
	}
	if !hasLazy {
		return "", false
	}
	s := mdTrimSpace(src)
	if s == "" {
		return lazy, true
	}
	placeholder := mdHasPrefixFold(s, "data:") || indexFold(s, "blank") >= 0 || indexFold(s, "placeholder") >= 0 ||
		indexFold(s, "loading") >= 0 || indexFold(s, "lazy") >= 0 || indexFold(s, "spacer") >= 0 ||
		indexFold(s, "pixel") >= 0
	if placeholder {
		return lazy, true
	}
	return "", false
}

func seen(name string, written []string) bool {
	for _, s := range written {
		if strings.EqualFold(s, name) {
			return true
		}
	}
	return false
}

func (w *sanitizer) writeAttribute(name, value string, hasValue bool) {
	w.buf = append(w.buf, ' ')
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		w.buf = append(w.buf, c)
	}
	if !hasValue {
		return
	}
	w.buf = append(w.buf, '=', '"')
	w.appendEscaped(value)
	w.buf = append(w.buf, '"')
}

func isAttributeName(name string) bool {
	if name == "" || !isASCIILetter(name[0]) {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if !isASCIILetter(c) && !isDigit(rune(c)) && c != '-' && c != '_' && c != ':' && c != '.' {
			return false
		}
	}
	return true
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

// ----- URLs -----

// checkURL returns the URL to write, or false to leave the attribute out: a URL with a scheme must have an allowed
// one; a relative URL is kept, made absolute when the options ask for it and the page has an address.
func (w *sanitizer) checkURL(decoded string, imageSource bool) (string, bool) {
	// As a browser reads a URL: no leading and trailing C0 controls and spaces, no tabs and line breaks anywhere.
	value := trimControls(decoded)
	if strings.ContainsAny(value, "\t\n\r") {
		value = strings.Map(func(r rune) rune {
			if r == '\t' || r == '\n' || r == '\r' {
				return -1
			}
			return r
		}, value)
	}
	if value == "" {
		return value, true
	}

	switch kind, colon := urlScheme(value); kind {
	case schemeInvalid:
		return "", false
	case schemePresent:
		scheme := value[:colon]
		if setHas(w.policy.schemes, scheme) {
			return value, true
		}
		if imageSource && w.policy.dataImages && strings.EqualFold(scheme, "data") && isDataImage(value) {
			return value, true
		}
		return "", false
	default:
		if w.policy.absoluteURLs {
			return w.absolute(value), true
		}
		return value, true
	}
}

func trimControls(s string) string {
	start, end := 0, len(s)
	for start < end && s[start] <= ' ' {
		start++
	}
	for end > start && s[end-1] <= ' ' {
		end--
	}
	return s[start:end]
}

const (
	schemeRelative = iota
	schemePresent
	schemeInvalid
)

// urlScheme: a scheme is letters, digits, '+', '-' and '.' after a letter, up to a ':' that comes before any '/',
// '?' or '#'. A ':' there after anything else makes the URL invalid here (left out), so no browser can read a
// scheme in it.
func urlScheme(url string) (kind, colon int) {
	plain := isASCIILetter(url[0])
	for i := 0; i < len(url); i++ {
		c := url[i]
		if c == ':' {
			if plain && i > 0 {
				return schemePresent, i
			}
			return schemeInvalid, i
		}
		if c == '/' || c == '?' || c == '#' {
			return schemeRelative, -1
		}
		if !isASCIILetter(c) && !isDigit(rune(c)) && c != '+' && c != '-' && c != '.' {
			plain = false
		}
	}
	return schemeRelative, -1
}

var dataImageTypes = []string{"image/png", "image/gif", "image/jpeg", "image/jpg", "image/webp", "image/avif",
	"image/bmp", "image/x-icon", "image/vnd.microsoft.icon"}

func isDataImage(url string) bool {
	rest := url[5:]
	for _, t := range dataImageTypes {
		if hasPrefixFold(rest, t) && len(rest) > len(t) && (rest[len(t)] == ';' || rest[len(t)] == ',') {
			return true
		}
	}
	return false
}

// absolute makes a relative URL absolute against the page; the URL as it is when the page has no address or the
// result has no allowed scheme.
func (w *sanitizer) absolute(relative string) string {
	base := w.doc.base
	if base == nil {
		return relative
	}
	resolved, ok := resolveLink(relative, base)
	if !ok {
		return relative
	}
	// made from the page's own address, so its scheme is the page's: still checked, as every other one is
	if kind, colon := urlScheme(resolved); kind == schemePresent && setHas(w.policy.schemes, resolved[:colon]) {
		return resolved
	}
	return relative
}

// checkSrcset returns the candidates of a srcset with an allowed URL, joined with ", "; false when none is left.
func (w *sanitizer) checkSrcset(srcset string) (string, bool) {
	var parts []string
	s := srcset
	i := 0
	for i < len(s) {
		for i < len(s) {
			if s[i] == ',' {
				i++
				continue
			}
			if space, size := whiteSpaceAt(s, i); space {
				i += size
				continue
			}
			break
		}
		if i >= len(s) {
			break
		}

		urlStart := i
		for i < len(s) {
			if space, _ := whiteSpaceAt(s, i); space {
				break
			}
			i++
		}
		url := s[urlStart:i]
		descriptor := ""
		if strings.HasSuffix(url, ",") {
			url = strings.TrimRight(url, ",")
		} else {
			descriptorStart := i
			for i < len(s) && s[i] != ',' {
				i++
			}
			descriptor = strings.TrimSpace(s[descriptorStart:i])
		}

		if url == "" {
			continue
		}
		// a data: URL holds commas: its candidate cannot be split from the next one safely
		if hasPrefixFold(url, "data:") {
			break
		}
		if checked, ok := w.checkURL(url, false); ok && checked != "" {
			if descriptor == "" {
				parts = append(parts, checked)
			} else {
				parts = append(parts, checked+" "+descriptor)
			}
		}
	}
	if len(parts) == 0 {
		return "", false
	}
	return strings.Join(parts, ", "), true
}

// whiteSpaceAt: whether s[i:] starts with a white-space char (as .NET char.IsWhiteSpace sees one), and its size.
func whiteSpaceAt(s string, i int) (bool, int) {
	c := s[i]
	if c < utf8.RuneSelf {
		return c == ' ' || c >= '\t' && c <= '\r', 1
	}
	r, size := utf8.DecodeRuneInString(s[i:])
	return unicode.IsSpace(r), size
}

// ----- CSS -----

// sanitizeStyle returns the declarations of a style attribute with an allowed property and a plain value, as
// "name: value; ...". A value is plain when it has no backslash (no CSS escapes), no comment, no '<', no ';' in
// quotes, its quotes are paired, and it calls no function that loads or runs something (url, image, expression, ...).
func (w *sanitizer) sanitizeStyle(css string) string {
	if css == "" {
		return ""
	}
	var result []byte
	for css != "" {
		declaration := css
		if semi := strings.IndexByte(css, ';'); semi >= 0 {
			declaration, css = css[:semi], css[semi+1:]
		} else {
			css = ""
		}
		colon := strings.IndexByte(declaration, ':')
		if colon <= 0 {
			continue
		}
		name := strings.TrimSpace(declaration[:colon])
		value := strings.TrimSpace(declaration[colon+1:])
		if name == "" || value == "" || !isCSSName(name) || !setHas(w.policy.cssProperties, name) || !isPlainCSSValue(value) {
			continue
		}
		if result != nil {
			result = append(result, "; "...)
		}
		result = append(result, asciiLower(name)...)
		result = append(result, ": "...)
		result = append(result, value...)
	}
	return string(result)
}

func isCSSName(name string) bool {
	for i := 0; i < len(name); i++ {
		if c := name[i]; !isASCIILetter(c) && c != '-' {
			return false
		}
	}
	return true
}

var forbiddenCSS = []string{"url", "image", "expression", "element(", "paint(", "binding", "behavior", "javascript", "vbscript", "src("}

func isPlainCSSValue(value string) bool {
	singles, doubles := 0, 0
	for _, r := range value {
		switch {
		case r < utf8.RuneSelf && (isASCIILetter(byte(r)) || isDigit(r)):
		case r == ' ' || r == '#' || r == '%' || r == '.' || r == ',' || r == '(' || r == ')' || r == '-' ||
			r == '+' || r == '!' || r == '/' || r == '_':
		case r == '\'':
			singles++
		case r == '"':
			doubles++
		case r > 127 && r <= 0xFFFF && unicode.IsLetter(r):
			// a font name in another script (.NET looks at UTF-16 chars: a char of a surrogate pair is no letter)
		default:
			return false
		}
	}
	if singles&1 != 0 || doubles&1 != 0 {
		return false
	}
	if strings.Contains(value, "/*") {
		return false
	}
	for _, function := range forbiddenCSS {
		if indexFold(value, function) >= 0 {
			return false
		}
	}
	return true
}
