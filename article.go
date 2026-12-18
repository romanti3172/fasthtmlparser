package fasthtmlparser

import (
	"math"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"
)

// Article is the main content of a page, as Document.Article found it: the text of the article without the menus,
// sidebars, comments, ads and footers around it, and what the page says about it (title, author, date, site,
// image). A field the page does not give is "".
type Article struct {
	// Title is from the page's metadata (JSON-LD, Open Graph, Twitter, Dublin Core), otherwise its <title> without
	// the site name, or its only <h1>.
	Title string
	// Byline is the author: from the metadata, otherwise from a byline in the page ("By John Smith").
	Byline string
	// Excerpt is a short description: from the metadata, otherwise the first paragraph of the article.
	Excerpt string
	// SiteName is the name of the site (og:site_name, the publisher in JSON-LD).
	SiteName string
	// PublishedTime is the publication time as the page gives it (datePublished, article:published_time), usually
	// ISO 8601.
	PublishedTime string
	// Image is the main image (og:image, twitter:image, the image in JSON-LD), absolute when the page has a URL;
	// only an http or https address (or a relative one on a page without a URL).
	Image string
	// Language is the language of the page (<html lang>).
	Language string
	// Content is the article as clean HTML: paragraphs, headings, lists, tables, links, images, quotes and code,
	// without scripts, styles, classes, ids, forms and the parts that are not the article. Links and images are
	// absolute when the page has a URL. It is safe to show: it is written by the sanitizer (Sanitize).
	Content string

	pageURL      string
	textOnce     sync.Once
	text         string
	markdownOnce sync.Once
	markdown     string
}

// TextContent returns the text of the article, with its paragraphs and lines (HTMLToTextLineBreaks of Content).
func (a *Article) TextContent() string {
	a.textOnce.Do(func() { a.text = HTMLToTextLineBreaks(a.Content) })
	return a.text
}

// Markdown returns the article as Markdown: headings, lists, links, images, tables, code blocks and quotes.
func (a *Article) Markdown() string {
	a.markdownOnce.Do(func() { a.markdown = ParseWithURL(a.Content, a.pageURL).Markdown() })
	return a.markdown
}

// Length returns the length of TextContent in UTF-16 code units, as .NET and JavaScript count it (len gives bytes).
func (a *Article) Length() int { return utf16Len(a.TextContent()) }

// Article returns the main content of the page, by the method of Mozilla's Readability (the reader view of
// Firefox): the article without the menus, sidebars, comments, ads and footers around it, with its title, author,
// date, site and image. Nil for a nil document and for a page in which no text was found.
//
// The page is not changed: the parts that are not the article are marked in the tag list, its text is counted in
// one pass, and the article is written as clean HTML by the sanitizer (Article.Content), from which
// Article.Markdown and Article.TextContent are made. Parse the page with ParseWithURL to get absolute links and
// images.
//
//  1. Scripts, styles, forms controls, menus, hidden elements and, by their class and id, the parts that are
//     unlikely to be content (sidebars, comments, footers, ads) are marked as left out.
//  2. The text of every element is counted once, in one pass: its length, commas and the text of its links.
//  3. Each paragraph (p, pre, td, a div with no blocks in it, the loose text of a div) of 25 chars and more gives
//     points to its parent, half of them to the grandparent and less to the next three ancestors; an ancestor
//     starts with points for its tag and its class and id. The points of an element are lowered by the share of
//     link text.
//  4. The element with most points, moved up the tree where its ancestors are as good, is the article, together
//     with those of its siblings that are good enough.
//  5. In the article, the parts that look like lists of links, forms, share buttons or ads are left out, and the
//     rest is written by the sanitizer with the attributes of content only.
//  6. When the article has less than 500 chars of text, it is looked for again with fewer rules, and the longest
//     one is taken.
func (d *Document) Article() *Article {
	if d == nil || len(d.nodes) == 0 {
		return nil
	}
	return newArticleExtractor(d).run()
}

// IsProbablyReadable is a quick test of whether the page has an article to take: enough paragraphs of text that
// are shown and are not in parts that look like sidebars or comments (Readability's isProbablyReaderable), with
// the defaults: a paragraph of 140 chars and more counts, and the page needs a score above 20. Much faster than
// Article: use it to pass over lists, search results and other pages without an article. False for a nil document.
func (d *Document) IsProbablyReadable() bool { return d.IsProbablyReadableWith(140, 20) }

// IsProbablyReadableWith is IsProbablyReadable with its thresholds: a paragraph counts when it has at least
// minContentLength chars of text; the page is readable when the paragraphs give more than minScore, each one the
// square root of its length less minContentLength.
func (d *Document) IsProbablyReadableWith(minContentLength int, minScore float64) bool {
	return d != nil && isProbablyReadable(d, minContentLength, minScore)
}

// ReadArticle parses the page and returns its article (see Document.Article); pageURL may be "". Nil for "" and
// for a page in which no text was found.
func ReadArticle(html, pageURL string) *Article {
	if html == "" {
		return nil
	}
	return ParseWithURL(html, pageURL).Article()
}

// IsProbablyReadableHTML parses the page and tells whether it has an article to take (see
// Document.IsProbablyReadable). False for "".
func IsProbablyReadableHTML(html string) bool {
	return html != "" && Parse(html).IsProbablyReadable()
}

// ----- the extractor -----

const (
	flagStripUnlikelys      = 1
	flagWeightClasses       = 2
	flagCleanConditionally  = 4
	articleCharThreshold    = 500
	articleTopCandidates    = 5
	articleShortElementSize = 4096 // UTF-16 code units of markup, see isShortElement
)

// The attribute flags of an element.
const (
	attrHidden uint16 = 1 << iota
	attrUnlikelyRole
	attrAuthorMark
	attrHashLink
	attrPresentation
	attrItempropName
	attrModalDialog
	attrHasClass // the element has a class attribute (with or without a value)
	attrHasID
	attrUnlikelyMatch // the class and id match the unlikely pattern and not the maybe-candidate one
	attrBylineMatch   // the class and id match the byline pattern
)

const (
	tableNotData byte = 1
	tableSummary byte = 2
)

// The ancestors of an element: it is in a <table>, in <code> / <pre>, in <figure>.
const (
	inTable byte = 1
	inCode  byte = 2
	inFig   byte = 4
)

type articleExtractor struct {
	doc   *Document
	src   string
	nodes []Node
	count int

	// read once from the attributes
	class, id  []string
	attributes []uint16
	weights    []int8 // the points of the class and the id (when classes are weighed)
	tableHints []byte
	ancestors  []byte

	metadata   articleMetadata
	dataTables []bool // of the current attempt
	pageByline string // the byline found in the page by the first attempt that found one
}

func newArticleExtractor(d *Document) *articleExtractor {
	n := len(d.nodes)
	e := &articleExtractor{
		doc:        d,
		src:        d.source,
		nodes:      d.nodes,
		count:      n,
		class:      make([]string, n),
		id:         make([]string, n),
		attributes: make([]uint16, n),
		weights:    make([]int8, n),
		tableHints: make([]byte, n),
		ancestors:  make([]byte, n),
	}
	e.readAttributes()
	return e
}

func (e *articleExtractor) has(i int, flag uint16) bool { return e.attributes[i]&flag != 0 }

// isProbablyReadable is Readability's isProbablyReaderable: enough shown paragraphs of text outside the parts that
// look like sidebars.
func isProbablyReadable(d *Document, minContentLength int, minScore float64) bool {
	nodes := d.nodes
	count := len(nodes)
	withBr := make([]bool, count)
	for i := range nodes {
		if n := &nodes[i]; n.key == int16(TagBr) && n.parent >= 0 && nodes[n.parent].key == int16(TagDiv) {
			withBr[n.parent] = true
		}
	}

	score := 0.0
	// The text of each candidate is read from its own markup: paragraphs nested in each other would read the
	// same text again and again. Past this many chars read the page counts as not readable.
	budget := 4*utf16Len(d.source) + 65536
	for i := range nodes {
		n := &nodes[i]
		key := n.key
		if key != int16(TagP) && key != int16(TagPre) && key != int16(TagArticle) && !withBr[i] {
			continue
		}
		if hasAttributeNamed(n, "hidden") {
			continue
		}
		if mdEqualFold(netTrim(n.Attr("aria-hidden")), "true") && !strings.Contains(n.Attr("class"), "fallback-image") {
			continue
		}
		if hiddenStyle.MatchString(n.Attr("style")) {
			continue
		}
		match := n.Attr("class") + " " + n.Attr("id")
		if unlikelyPattern.MatchString(match) && !maybeCandidatePattern.MatchString(match) {
			continue
		}
		if key == int16(TagP) {
			inItem := false
			for a := n.parent; a >= 0 && !inItem; a = nodes[a].parent {
				inItem = nodes[a].key == int16(TagLi)
			}
			if inItem {
				continue
			}
		}

		// textContent.trim(): the whitespace inside counts
		budget -= utf16Len(d.source[n.start:n.end])
		if budget < 0 {
			return false
		}
		length := rawTextLength(d, i)
		if length < minContentLength {
			continue
		}
		score += math.Sqrt(float64(length - minContentLength))
		if score > minScore {
			return true
		}
	}
	return false
}

func hasAttributeNamed(n *Node, name string) bool {
	scanner := attributeScanner(n)
	src := n.doc.source
	for {
		nameStart, nameLen, _, _, ok := scanner.next()
		if !ok {
			return false
		}
		if mdEqualFold(src[nameStart:nameStart+nameLen], name) {
			return true
		}
	}
}

// ----- one attempt -----

type articleStats struct {
	own, text, commas, link            int32 // link: the text of links, a "#" link counted at 0.3
	inlineText, inlineCommas, inlineLk int32 // the text that no block inside the element holds
	p, img, li, input, embed           int32
	tr, td, th, tables                 int32
	headingText, listText, textishText int32
	words                              int32 // non-whitespace chars of the element's own text
	allWords                           int32 // the same of all its text
	elements                           int32 // child elements that are not left out
	maxCells                           int32 // the most cells of a row in it
	blockInside, anyBlock, dataHints   bool
	video, dataTableInside             bool
	reached                            bool // an element the pass went through (not inside a left-out one)
}

type articleAttempt struct {
	content    string
	textLength int
}

func (e *articleExtractor) run() *Article {
	e.metadata = e.readMetadata()
	title := e.metadata.title
	if title == "" {
		title = e.articleTitle()
	}

	var best *articleAttempt
	flags := flagStripUnlikelys | flagWeightClasses | flagCleanConditionally
	for {
		attempt := e.grab(flags, title)
		if best == nil || attempt.textLength > best.textLength {
			best = attempt
		}
		if attempt.textLength >= articleCharThreshold {
			break
		}
		switch {
		case flags&flagStripUnlikelys != 0:
			flags &^= flagStripUnlikelys
		case flags&flagWeightClasses != 0:
			flags &^= flagWeightClasses
		case flags&flagCleanConditionally != 0:
			flags &^= flagCleanConditionally
		default:
			goto done
		}
	}
done:
	if best.textLength == 0 {
		return nil
	}

	excerpt := e.metadata.excerpt
	if netTrim(excerpt) == "" {
		excerpt = Parse(best.content).Find(By(TagP)).Text()
	}
	byline := e.metadata.byline
	if byline == "" {
		byline = e.pageByline
	}
	return &Article{
		Title:         netTrim(title),
		Byline:        netTrim(byline),
		Excerpt:       netTrim(excerpt),
		SiteName:      netTrim(e.metadata.siteName),
		PublishedTime: netTrim(e.metadata.publishedTime),
		Image:         netTrim(e.metadata.image),
		Language:      netTrim(e.language()),
		Content:       best.content,
		pageURL:       e.doc.url,
	}
}

// articleContentPolicy is what the article keeps: the tags and attributes of content, no classes, ids or styles;
// the text of a formula stays, as text; lazy images get their real address.
var articleContentPolicy = sync.OnceValue(func() *sanitizePolicy {
	o := NewSanitizeOptions()
	o.RemovedWithContent.Remove("math")
	o.AllowedTags = NewStringSet(
		"a", "abbr", "address", "article", "b", "bdi", "bdo", "big", "blockquote", "br", "caption", "center", "cite",
		"code", "col", "colgroup", "data", "dd", "del", "details", "dfn", "div", "dl", "dt", "em", "figcaption",
		"figure", "h1", "h2", "h3", "h4", "h5", "h6", "header", "hr", "i", "img", "ins", "kbd", "li", "main", "mark",
		"ol", "p", "picture", "pre", "q", "rp", "rt", "ruby", "s", "samp", "section", "small", "source", "span",
		"strike", "strong", "sub", "summary", "sup", "table", "tbody", "td", "tfoot", "th", "thead", "time", "tr",
		"tt", "u", "ul", "var", "wbr")
	o.AllowedAttributes = NewStringSet(
		"abbr", "alt", "cite", "colspan", "datetime", "dir", "headers", "height", "href", "lang", "open", "reversed",
		"rowspan", "scope", "sizes", "span", "src", "srcset", "start", "title", "type", "value", "width")
	p := newSanitizePolicy(o)
	p.lazyImages = true
	return p
})

func (e *articleExtractor) grab(flags int, title string) *articleAttempt {
	excluded := e.exclude(flags, title)
	stats := e.countText(excluded)

	var siblings []int
	if top, score, initialized := e.topCandidate(flags, stats); top >= 0 {
		siblings = e.siblings(top, stats, score, initialized)
	} else {
		siblings = e.fallback(stats)
	}

	clean := e.clean(flags, excluded, stats)

	capacity := 0
	for _, s := range siblings {
		capacity += int(e.nodes[s].end-e.nodes[s].start) + 1
	}

	// Readability's renames: a div with no blocks in it is a paragraph, an h1 in the article an h2, and a part of
	// the article that is not a common block (a td, a form, a span) a div.
	renames := make([]int16, e.count)
	for i := range e.count {
		s := &stats[i]
		if !s.reached {
			continue
		}
		switch e.nodes[i].key {
		case int16(TagDiv):
			if !s.anyBlock {
				renames[i] = int16(TagP) + 1
			}
		case int16(TagH1):
			renames[i] = int16(TagH2) + 1
		}
	}
	for _, s := range siblings {
		switch Tag(e.nodes[s].key) {
		case TagDiv, TagArticle, TagSection, TagP, TagOl, TagUl, TagPre, TagBlockquote, TagTable, TagFigure, TagMain,
			TagH1, TagH2, TagH3, TagH4, TagH5, TagH6, TagBody, TagHtml:
			if e.nodes[s].key >= 0 {
				continue
			}
		}
		renames[s] = int16(TagDiv) + 1
	}

	w := newSanitizer(e.doc, articleContentPolicy(), capacity/2)
	for _, s := range siblings {
		if clean[s] {
			continue
		}
		n := &e.nodes[s]
		w.writeParts(s, int(n.start), int(n.end), clean, renames)
	}
	content := string(w.buf)
	return &articleAttempt{content: content, textLength: utf16Len(HTMLToText(content))}
}

// ----- the attributes -----

var unlikelyRoles = []string{"menu", "menubar", "complementary", "navigation", "alert", "alertdialog", "dialog"}

func (e *articleExtractor) readAttributes() {
	src := e.src
	for i := range e.count {
		n := &e.nodes[i]
		parent := int(n.parent)
		var inherited byte
		pk := int16(-1)
		if parent >= 0 {
			inherited = e.ancestors[parent]
			pk = e.nodes[parent].key
		}
		switch pk {
		case int16(TagTable):
			inherited |= inTable
		case int16(TagCode), int16(TagPre):
			inherited |= inCode
		case int16(TagFigure):
			inherited |= inFig
		}
		e.ancestors[i] = inherited

		if !isElement(n) {
			continue
		}

		scanner := attributeScanner(n)
		var flags uint16
		modal, dialog := false, false
		for {
			nameStart, nameLen, valueStart, valueLen, ok := scanner.next()
			if !ok {
				break
			}
			name := src[nameStart : nameStart+nameLen]
			value := ""
			if valueStart >= 0 {
				value = src[valueStart : valueStart+valueLen]
			}
			switch {
			case mdEqualFold(name, "class"):
				if flags&(attrHasClass) == 0 {
					e.class[i] = decodeHTML(value, true)
					flags |= attrHasClass
				}
			case mdEqualFold(name, "id"):
				if flags&(attrHasID) == 0 {
					e.id[i] = decodeHTML(value, true)
					flags |= attrHasID
				}
			case mdEqualFold(name, "hidden"):
				flags |= attrHidden
			case mdEqualFold(name, "aria-hidden"):
				if mdEqualFold(netTrim(value), "true") {
					flags |= attrHidden
				}
			case mdEqualFold(name, "style"):
				if hiddenStyle.MatchString(decodeHTML(value, true)) {
					flags |= attrHidden
				}
			case mdEqualFold(name, "role"):
				role := netTrim(value)
				for _, unlikely := range unlikelyRoles {
					if mdEqualFold(role, unlikely) {
						flags |= attrUnlikelyRole
					}
				}
				if mdEqualFold(role, "presentation") {
					flags |= attrPresentation
				}
				if mdEqualFold(role, "dialog") {
					dialog = true
				}
			case mdEqualFold(name, "aria-modal"):
				modal = mdEqualFold(netTrim(value), "true")
			case mdEqualFold(name, "summary"):
				if netTrim(value) != "" {
					e.tableHints[i] |= tableSummary
				}
			case mdEqualFold(name, "datatable"):
				if netTrim(value) == "0" {
					e.tableHints[i] |= tableNotData
				}
			case mdEqualFold(name, "rel"):
				if mdEqualFold(netTrim(value), "author") {
					flags |= attrAuthorMark
				}
			case mdEqualFold(name, "itemprop"):
				if indexFold(value, "author") >= 0 {
					flags |= attrAuthorMark
				}
				if indexFold(value, "name") >= 0 {
					flags |= attrItempropName
				}
			case mdEqualFold(name, "href"):
				if strings.HasPrefix(netTrimStart(value), "#") {
					flags |= attrHashLink
				}
			}
		}
		if modal && dialog {
			flags |= attrModalDialog
		}
		e.attributes[i] = flags
		if flags&(attrHasClass|attrHasID) != 0 {
			e.readClassAndID(i)
		}
	}
}

// matchString is the class and the id, as Readability matches them: "class id".
func (e *articleExtractor) matchString(i int) string {
	hasClass := e.attributes[i]&(attrHasClass) != 0
	hasID := e.attributes[i]&(attrHasID) != 0
	switch {
	case !hasClass:
		return e.id[i]
	case !hasID:
		return e.class[i]
	}
	return e.class[i] + " " + e.id[i]
}

func (e *articleExtractor) classWeight(i, flags int) int {
	if flags&flagWeightClasses == 0 {
		return 0
	}
	return int(e.weights[i])
}

// readClassAndID matches the class and the id with Readability's patterns once, for every attempt.
func (e *articleExtractor) readClassAndID(i int) {
	weight := 0
	for _, s := range [2]string{e.class[i], e.id[i]} {
		if s == "" {
			continue
		}
		if matchNegative(s) {
			weight -= 25
		}
		if positivePattern.MatchString(s) {
			weight += 25
		}
	}
	e.weights[i] = int8(weight)

	match := foldForLiterals(e.matchString(i))
	if unlikelyPattern.matchFolded(match) && !maybeCandidatePattern.matchFolded(match) {
		e.attributes[i] |= attrUnlikelyMatch
	}
	if bylinePattern.matchFolded(match) {
		e.attributes[i] |= attrBylineMatch
	}
}

// ----- what is left out -----

var articleRemovedTags = tagSet(TagScript, TagStyle, TagNoscript, TagTemplate, TagTitle, TagMeta, TagLink, TagBase,
	TagSvg, TagIframe, TagObject, TagEmbed, TagApplet, TagCanvas, TagAudio, TagVideo, TagButton, TagSelect,
	TagTextarea, TagInput, TagOption, TagOptgroup, TagDatalist, TagDialog, TagFrameset, TagFrame, TagNoembed,
	TagNoframes, TagParam, TagSource, TagTrack, TagMap, TagArea)

// isShortElement: a byline, a title heading, an ad label are short: an element with more markup than this is none
// of them, and its text is not read (on deeply nested markup reading it for every element would take quadratic
// time). Measured in UTF-16 code units, as .NET does.
func (e *articleExtractor) isShortElement(n *Node) bool {
	span := e.src[n.start:n.end]
	if len(span) <= articleShortElementSize {
		return true
	}
	if len(span) > 3*articleShortElementSize {
		return false
	}
	return utf16Len(span) <= articleShortElementSize
}

// exclude returns the tags left out of this attempt, with what is inside them, and records the byline found in
// the page, if it is used.
func (e *articleExtractor) exclude(flags int, title string) []bool {
	excluded := make([]bool, e.count)
	strip := flags&flagStripUnlikelys != 0
	lookForByline := e.metadata.byline == "" && e.pageByline == ""
	lookForTitle := title != ""

	for i := range e.count {
		n := &e.nodes[i]
		parent := n.parent
		if parent >= 0 && excluded[parent] || !isElement(n) {
			excluded[i] = true
			continue
		}

		key := int(n.key)
		if key >= 0 && articleRemovedTags[key] || e.has(i, attrHidden) || e.has(i, attrModalDialog) {
			excluded[i] = true
			continue
		}
		if key == int(TagHtml) || key == int(TagHead) {
			continue
		}

		if lookForByline && e.isShortElement(n) &&
			(e.has(i, attrAuthorMark) || e.has(i, attrBylineMatch)) {
			// Readability measures textContent with its whitespace, only trimmed: a block laid out over many
			// indented lines is no byline
			text := ""
			if raw := rawTextLength(e.doc, i); raw > 0 && raw < 100 {
				text = n.Text()
			}
			if text != "" {
				// a part of it marked as the name is the more exact byline
				end := n.end
				for k := i + 1; k < e.count && e.nodes[k].start <= end; k++ {
					if e.has(k, attrItempropName) {
						if name := e.nodes[k].Text(); name != "" {
							text = name
							break
						}
					}
				}
				e.pageByline = text // found once: Readability keeps it for the next attempts
				lookForByline = false
				excluded[i] = true
				continue
			}
		}

		if lookForTitle && (key == int(TagH1) || key == int(TagH2)) && e.isShortElement(n) {
			if heading := n.Text(); heading != "" && textSimilarity(title, heading) > 0.75 {
				lookForTitle = false
				excluded[i] = true
				continue
			}
		}

		if strip && key != int(TagBody) {
			if e.has(i, attrUnlikelyRole) {
				excluded[i] = true
				continue
			}
			if key != int(TagA) && e.ancestors[i]&(inTable|inCode) == 0 && e.has(i, attrUnlikelyMatch) {
				excluded[i] = true
				continue
			}
		}
	}
	return excluded
}

func (e *articleExtractor) hasClassOrIDFlag(i int) bool {
	return e.attributes[i]&(attrHasClass|attrHasID) != 0
}

// ----- the text -----

// textUnit reads one char of text at s[i] as .NET reads it: a character reference is one char (the first of what
// it decodes to), a char outside the BMP two (a surrogate pair). It returns the first rune, how many UTF-16 code
// units it counts, whether it is white space (char.IsWhiteSpace) and the bytes read.
func textUnit(s string, i int) (r rune, units int, space bool, size int) {
	c := s[i]
	if c == '&' {
		if consumed, value := decodeReference(s[i+1:]); consumed > 0 {
			r, _ = utf8.DecodeRuneInString(value)
			return r, 1, r <= 0xFFFF && netIsSpace(r), consumed + 1
		}
		return '&', 1, false, 1
	}
	if c < utf8.RuneSelf {
		return rune(c), 1, c == ' ' || c >= '\t' && c <= '\r', 1
	}
	r, size = utf8.DecodeRuneInString(s[i:])
	if r > 0xFFFF {
		return r, 2, false, size
	}
	return r, 1, netIsSpace(r), size
}

// rawTextLength is the length of the text of an element as the DOM's textContent.trim() gives it, in UTF-16 code
// units: every char counts, whitespace too, a character reference as one; scripts, styles and comments give
// nothing.
func rawTextLength(d *Document, index int) int {
	nodes := d.nodes
	count := len(nodes)
	n := &nodes[index]
	if n.innerStart <= 0 || n.innerEnd <= 0 {
		return 0
	}
	src := d.source
	end := min(int(n.innerEnd)+1, len(src))
	total, first, last := 0, -1, 0
	countText := func(t string) {
		for i := 0; i < len(t); {
			if t[i] == '<' && isMarkupStart(t, i) {
				gt := strings.IndexByte(t[i+1:], '>')
				if gt < 0 {
					return
				}
				i += gt + 2
				continue
			}
			_, units, space, size := textUnit(t, i)
			i += size
			if !space {
				if first < 0 {
					first = total
				}
				last = total + units
			}
			total += units
		}
	}

	pos := int(n.innerStart)
	for k := index + 1; k < count; k++ {
		child := &nodes[k]
		if int(child.start) >= end {
			break
		}
		if int(child.start) > pos {
			countText(src[pos:child.start])
		}
		ck := child.key
		if !isElement(child) || ck == int16(TagScript) || ck == int16(TagStyle) || ck == int16(TagNoscript) || ck == int16(TagTemplate) {
			pos = max(pos, int(child.end)+1)
			childEnd := child.end
			for k+1 < count && nodes[k+1].start <= childEnd {
				k++
			}
		} else if child.innerStart > 0 && child.innerEnd > 0 {
			pos = max(pos, int(child.innerStart))
		} else {
			pos = max(pos, int(child.end)+1)
		}
	}
	if end > pos {
		countText(src[pos:end])
	}
	if first < 0 {
		return 0
	}
	return last - first
}

// countText counts the text of every element that is not left out, in one pass: each piece of text between two
// tags belongs to the innermost element open there, and then to all its ancestors.
func (e *articleExtractor) countText(excluded []bool) []articleStats {
	stats := make([]articleStats, e.count)
	stack := make([]int, 0, 64)
	pos := 0
	src := e.src
	nodes := e.nodes

	for i := 0; i < e.count; i++ {
		n := &nodes[i]
		tagStart := int(n.start)

		for len(stack) > 0 && int(nodes[stack[len(stack)-1]].end) < tagStart {
			open := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			gap(src, pos, int(nodes[open].innerEnd)+1, &stats[open])
			pos = max(pos, int(nodes[open].end)+1)
		}
		if len(stack) > 0 {
			gap(src, pos, tagStart, &stats[stack[len(stack)-1]])
		}

		container := n.innerStart > 0 && n.innerEnd > 0
		if container {
			pos = int(n.innerStart)
		} else {
			pos = int(n.end) + 1
		}

		if excluded[i] {
			if key := n.key; len(stack) > 0 && isElement(n) && key >= 0 {
				owner := &stats[stack[len(stack)-1]]
				switch Tag(key) {
				case TagInput, TagSelect, TagTextarea, TagButton:
					owner.input++
				case TagIframe, TagObject, TagEmbed:
					if isVideo(n) {
						owner.video = true
					} else {
						owner.embed++
					}
				}
			}
			nodeEnd := n.end
			pos = max(pos, int(nodeEnd)+1)
			for i+1 < e.count && nodes[i+1].start <= nodeEnd {
				i++
			}
			continue
		}

		stats[i].reached = true
		if container && (n.key < 0 || !voidTags[n.key]) {
			stack = append(stack, i)
		}
	}

	for len(stack) > 0 {
		open := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		gap(src, pos, int(nodes[open].innerEnd)+1, &stats[open])
		pos = max(pos, int(nodes[open].end)+1)
	}

	// From the last tag to the first: every element is done before its parent.
	for i := e.count - 1; i >= 0; i-- {
		s := &stats[i]
		if !s.reached {
			continue
		}
		n := &nodes[i]
		key := int(n.key)
		s.text += s.own
		s.inlineText += s.own
		s.allWords += s.words
		if key == int(TagA) {
			if e.has(i, attrHashLink) {
				s.link = int32(float64(s.text) * 0.3)
			} else {
				s.link = s.text
			}
		}

		parent := n.parent
		if parent < 0 || !stats[parent].reached {
			continue
		}
		p := &stats[parent]
		p.text += s.text
		p.allWords += s.allWords
		p.commas += s.commas
		p.link += s.link
		p.p += s.p + b2i(key == int(TagP))
		p.img += s.img + b2i(key == int(TagImg))
		p.li += s.li + b2i(key == int(TagLi))
		p.input += s.input
		p.embed += s.embed
		p.tr += s.tr + b2i(key == int(TagTr))
		p.td += s.td + b2i(key == int(TagTd))
		p.th += s.th + b2i(key == int(TagTh))
		p.tables += s.tables + b2i(key == int(TagTable))
		p.dataHints = p.dataHints || s.dataHints || key == int(TagThead) || key == int(TagTfoot) ||
			key == int(TagColgroup) || key == int(TagCol) || key == int(TagTh) || key == int(TagCaption) && s.text > 0
		p.headingText += s.headingText
		if key >= int(TagH1) && key <= int(TagH6) {
			p.headingText += s.text
		}
		if key == int(TagUl) || key == int(TagOl) {
			p.listText += s.text
		} else {
			p.listText += s.listText
		}
		p.textishText += s.textishText
		if key >= 0 && textishTags[key] {
			p.textishText += s.text
		}
		p.video = p.video || s.video
		p.elements++
		if key == int(TagTr) {
			p.maxCells = max(p.maxCells, s.td+s.th)
		} else {
			p.maxCells = max(p.maxCells, s.maxCells)
		}
		p.dataTableInside = p.dataTableInside || s.dataTableInside || key == int(TagTable) && e.isDataTable(i, s)

		block := key >= 0 && blockTags[key]
		p.blockInside = p.blockInside || s.blockInside || key >= 0 && divToPTags[key]
		p.anyBlock = p.anyBlock || s.anyBlock || key >= 0 && (blockTags[key] || divToPTags[key])
		if !block {
			p.inlineText += s.inlineText
			p.inlineCommas += s.inlineCommas
			if key == int(TagA) {
				p.inlineLk += s.link
			} else {
				p.inlineLk += s.inlineLk
			}
		}
	}
	return stats
}

func b2i(b bool) int32 {
	if b {
		return 1
	}
	return 0
}

// gap counts the text of src[from:to): whitespace runs as one char, a character reference as one.
func gap(src string, from, to int, owner *articleStats) {
	if to > len(src) {
		to = len(src)
	}
	if to <= from {
		return
	}
	t := src[from:to]
	var length, commas, words int32
	space := false
	for i := 0; i < len(t); {
		if t[i] == '<' && isMarkupStart(t, i) {
			gt := strings.IndexByte(t[i+1:], '>')
			if gt < 0 {
				break
			}
			i += gt + 2
			continue
		}
		r, units, isSpace, size := textUnit(t, i)
		i += size
		if isSpace {
			if !space {
				length++
			}
			space = true
			continue
		}
		space = false
		length += int32(units)
		words += int32(units)
		if units == 1 {
			switch r {
			case ',', '،', '﹐', '︐', '︑', '⹁', '⸴', '⸲', '，':
				commas++
			}
		}
	}
	owner.own += length
	owner.words += words
	owner.commas += commas
	owner.inlineCommas += commas
}

// divToPTags: the tags whose presence makes a div a container rather than a paragraph (Readability's
// DIV_TO_P_ELEMS).
var divToPTags = tagSet(TagBlockquote, TagDl, TagDiv, TagImg, TagOl, TagP, TagPre, TagTable, TagUl)

// blockTags: the tags that end a run of loose text in a div.
var blockTags = tagSet(TagAddress, TagArticle, TagAside, TagBlockquote, TagDetails, TagDialog, TagDd, TagDiv, TagDl,
	TagDt, TagFieldset, TagFigcaption, TagFigure, TagFooter, TagForm, TagH1, TagH2, TagH3, TagH4, TagH5, TagH6,
	TagHeader, TagHgroup, TagHr, TagLi, TagMain, TagNav, TagOl, TagP, TagPre, TagSection, TagTable, TagUl, TagTr,
	TagTd, TagTh, TagTbody, TagThead, TagTfoot, TagCaption, TagImg, TagBody, TagHtml)

// textishTags: Readability's "textish" tags of _getTextDensity: span, li, td and DIV_TO_P_ELEMS.
var textishTags = tagSet(TagSpan, TagLi, TagTd, TagBlockquote, TagDl, TagDiv, TagImg, TagOl, TagP, TagPre,
	TagTable, TagUl)

func isVideo(n *Node) bool {
	src := n.doc.source
	scanner := attributeScanner(n)
	for {
		_, _, valueStart, valueLen, ok := scanner.next()
		if !ok {
			break
		}
		if valueStart >= 0 && videosPattern.MatchString(src[valueStart:valueStart+valueLen]) {
			return true
		}
	}
	if n.key == int16(TagObject) && n.innerStart > 0 && n.innerEnd >= n.innerStart {
		return videosPattern.MatchString(src[n.innerStart:n.innerEnd])
	}
	return false
}

func linkDensity(s *articleStats) float64 {
	if s.text == 0 {
		return 0
	}
	return float64(s.link) / float64(s.text)
}

// ----- the candidates -----

func (e *articleExtractor) topCandidate(flags int, stats []articleStats) (int, []float64, []bool) {
	score := make([]float64, e.count)
	initialized := make([]bool, e.count)
	merged := make([]bool, e.count)

	for i := range e.count {
		s := &stats[i]
		if !s.reached || merged[i] {
			continue
		}
		n := &e.nodes[i]
		key := n.key
		paragraph := false
		switch Tag(key) {
		case TagP, TagPre, TagTd, TagSection, TagH2, TagH3, TagH4, TagH5, TagH6:
			paragraph = key >= 0
		case TagDiv:
			paragraph = key >= 0 && !s.blockInside
		}

		// A div with only a <p> in it and no text of its own is that paragraph (Readability puts the p in its place).
		if key == int16(TagDiv) && s.elements == 1 && s.words == 0 && linkDensity(s) < 0.25 {
			if only := e.onlyChild(i, stats); only >= 0 && e.nodes[only].key == int16(TagP) {
				merged[only] = true
				paragraph = true
			}
		}

		if paragraph {
			if s.text >= 25 && n.parent >= 0 {
				e.score(int(n.parent), 1+int(s.commas)+1+min(int(s.text)/100, 3), flags, score, initialized)
			}
		} else if key == int16(TagDiv) && s.inlineText >= 25 {
			// the loose text of a div with blocks in it: Readability puts it in a <p> of its own
			e.score(i, 1+int(s.inlineCommas)+1+min(int(s.inlineText)/100, 3), flags, score, initialized)
		}
	}

	// the points of an element are lowered by the share of the text of its links
	var candidates []int
	for i := range e.count {
		if !initialized[i] {
			continue
		}
		score[i] *= 1 - linkDensity(&stats[i])
		candidates = append(candidates, i)
	}
	if len(candidates) == 0 {
		return -1, score, initialized
	}

	slices.SortFunc(candidates, func(a, b int) int {
		switch {
		case score[b] < score[a]:
			return -1
		case score[b] > score[a]:
			return 1
		}
		return a - b
	})
	top := candidates[0]
	if e.isBody(top) {
		return -1, score, initialized
	}

	// When three of the other good candidates are inside one ancestor of the best one, that ancestor is the article.
	var alternatives []int
	for k := 1; k < min(articleTopCandidates, len(candidates)); k++ {
		if score[candidates[k]]/score[top] >= 0.75 {
			alternatives = append(alternatives, candidates[k])
		}
	}
	if len(alternatives) >= 3 {
		for ancestor := e.parentOf(top); ancestor >= 0 && !e.isBody(ancestor); ancestor = e.parentOf(ancestor) {
			inside := 0
			for _, a := range alternatives {
				if e.isAncestor(ancestor, a) {
					inside++
				}
			}
			if inside >= 3 {
				top = ancestor
				break
			}
		}
	}
	if !initialized[top] {
		e.initialize(top, flags, score, initialized)
	}

	// Up the tree while the parent has more points; an ancestor with much less ends the search.
	parentOfTop := e.parentOf(top)
	lastScore := score[top]
	threshold := lastScore / 3
	for parentOfTop >= 0 && !e.isBody(parentOfTop) {
		if !initialized[parentOfTop] {
			parentOfTop = e.parentOf(parentOfTop)
			continue
		}
		parentScore := score[parentOfTop]
		if parentScore < threshold {
			break
		}
		if parentScore > lastScore {
			top = parentOfTop
			break
		}
		lastScore = parentScore
		parentOfTop = e.parentOf(parentOfTop)
	}

	// An only child is its parent's content.
	for parent := e.parentOf(top); parent >= 0 && !e.isBody(parent) && stats[parent].elements == 1; parent = e.parentOf(top) {
		top = parent
	}
	if !initialized[top] {
		e.initialize(top, flags, score, initialized)
	}
	return top, score, initialized
}

func (e *articleExtractor) score(start, points, flags int, score []float64, initialized []bool) {
	ancestor := start
	for level := 0; level < 5 && ancestor >= 0; level, ancestor = level+1, e.parentOf(ancestor) {
		// Readability skips the root element: its parent is the document
		if e.nodes[ancestor].key == int16(TagHtml) {
			continue
		}
		if !initialized[ancestor] {
			e.initialize(ancestor, flags, score, initialized)
		}
		divider := 1.0
		switch {
		case level == 1:
			divider = 2
		case level > 1:
			divider = float64(level * 3)
		}
		score[ancestor] += float64(points) / divider
	}
}

func (e *articleExtractor) initialize(i, flags int, score []float64, initialized []bool) {
	initialized[i] = true
	var s float64
	if key := e.nodes[i].key; key >= 0 {
		switch Tag(key) {
		case TagDiv:
			s = 5
		case TagPre, TagTd, TagBlockquote:
			s = 3
		case TagAddress, TagOl, TagUl, TagDl, TagDd, TagDt, TagLi, TagForm:
			s = -3
		case TagH1, TagH2, TagH3, TagH4, TagH5, TagH6, TagTh:
			s = -5
		}
	}
	score[i] = s + float64(e.classWeight(i, flags))
}

func (e *articleExtractor) parentOf(i int) int { return int(e.nodes[i].parent) }

func (e *articleExtractor) isBody(i int) bool {
	k := e.nodes[i].key
	return k == int16(TagBody) || k == int16(TagHtml)
}

func (e *articleExtractor) isAncestor(ancestor, i int) bool {
	for p := e.parentOf(i); p >= 0; p = e.parentOf(p) {
		if p == ancestor {
			return true
		}
	}
	return false
}

func (e *articleExtractor) onlyChild(parent int, stats []articleStats) int {
	end := e.nodes[parent].end
	for i := parent + 1; i < e.count && e.nodes[i].start <= end; i++ {
		if int(e.nodes[i].parent) == parent && stats[i].reached {
			return i
		}
	}
	return -1
}

// children returns the elements of an element, in order, that are not left out.
func (e *articleExtractor) children(parent int, stats []articleStats) []int {
	var children []int
	end := int32(math.MaxInt32)
	if parent >= 0 {
		end = e.nodes[parent].end
	}
	for i := parent + 1; i < e.count; i++ {
		n := &e.nodes[i]
		if n.start > end {
			break
		}
		if int(n.parent) == parent && stats[i].reached {
			children = append(children, i)
		}
	}
	return children
}

// siblings returns the best one and those of its siblings that are good enough.
func (e *articleExtractor) siblings(top int, stats []articleStats, score []float64, initialized []bool) []int {
	parent := e.parentOf(top)
	if parent < 0 {
		return []int{top}
	}

	var result []int
	threshold := max(10, score[top]*0.2)
	topHasClass := e.attributes[top]&(attrHasClass) != 0
	topClass := e.class[top]

	for _, sibling := range e.children(parent, stats) {
		if sibling == top {
			result = append(result, sibling)
			continue
		}
		bonus := 0.0
		if topHasClass && topClass != "" && e.attributes[sibling]&(attrHasClass) != 0 && topClass == e.class[sibling] {
			bonus += score[top] * 0.2
		}

		if initialized[sibling] && score[sibling]+bonus >= threshold {
			result = append(result, sibling)
		} else if e.nodes[sibling].key == int16(TagP) {
			s := &stats[sibling]
			density := linkDensity(s)
			if s.text > 80 && density < 0.25 {
				result = append(result, sibling)
			} else if s.text < 80 && s.text > 0 && density == 0 {
				if text := e.nodes[sibling].Text(); strings.Contains(text, ". ") || strings.HasSuffix(text, ".") {
					result = append(result, sibling)
				}
			}
		}
	}
	return result
}

// fallback: no candidate, the body is the article (or the whole page, when it has no body).
func (e *articleExtractor) fallback(stats []articleStats) []int {
	for i := range e.count {
		if e.nodes[i].key == int16(TagBody) && stats[i].reached {
			return []int{i}
		}
	}
	return e.children(-1, stats)
}

// ----- cleaning the article -----

// clean returns the parts of the article that are left out of it: lists of links, forms, share buttons and the
// like.
func (e *articleExtractor) clean(flags int, excluded []bool, stats []articleStats) []bool {
	clean := slices.Clone(excluded)
	conditionally := flags&flagCleanConditionally != 0

	e.dataTables = make([]bool, e.count)
	for i := range e.count {
		if stats[i].reached && e.nodes[i].key == int16(TagTable) {
			e.dataTables[i] = e.isDataTable(i, &stats[i])
		}
	}

	for i := range e.count {
		s := &stats[i]
		if !s.reached || clean[i] {
			continue
		}
		if parent := e.parentOf(i); parent >= 0 && clean[parent] {
			clean[i] = true
			continue
		}

		key := e.nodes[i].key

		// headings that look like the parts of a page around the article
		if (key == int16(TagH1) || key == int16(TagH2)) && e.classWeight(i, flags) < 0 {
			clean[i] = true
			continue
		}
		if e.hasClassOrIDFlag(i) && s.text < 500 && sharePattern(e.matchString(i)) {
			clean[i] = true
			continue
		}
		// what Readability's _clean removes from the article
		if key == int16(TagAside) || key == int16(TagFooter) {
			clean[i] = true
			continue
		}
		// an empty paragraph
		if (key == int16(TagP) || key == int16(TagDiv) && !s.anyBlock) && s.allWords == 0 && s.img == 0 && s.embed == 0 && !s.video {
			clean[i] = true
			continue
		}
		if conditionally {
			switch key {
			case int16(TagForm), int16(TagFieldset), int16(TagTable), int16(TagUl), int16(TagDiv):
				clean[i] = e.shouldClean(i, key, flags, s)
			}
		}
	}
	return clean
}

// shouldClean is Readability's _cleanConditionally: whether an element of the article is more likely not a part
// of it.
func (e *articleExtractor) shouldClean(i int, key int16, flags int, s *articleStats) bool {
	isList := key == int16(TagUl) || key == int16(TagOl) || s.text > 0 && float64(s.listText)/float64(s.text) > 0.9

	if key == int16(TagTable) && e.dataTables[i] {
		return false
	}
	if e.ancestors[i]&inTable != 0 && e.inDataTable(i) {
		return false
	}
	if e.ancestors[i]&inCode != 0 {
		return false
	}
	if s.dataTableInside {
		return false
	}

	weight := e.classWeight(i, flags)
	if weight < 0 {
		return true
	}
	if s.commas >= 10 {
		return false
	}
	if s.video {
		return false
	}

	if n := &e.nodes[i]; s.text < 40 && e.isShortElement(n) {
		if text := n.Text(); adWordsPattern.MatchString(text) || loadingWordsPattern.MatchString(text) {
			return true
		}
	}

	p, img, li, input, embed := int(s.p), int(s.img), int(s.li)-100, int(s.input), int(s.embed)
	text := int(s.text)
	density := linkDensity(s)
	headingDensity, textDensity := 0.0, 0.0
	if text != 0 {
		headingDensity = float64(s.headingText) / float64(text)
		textDensity = float64(s.textishText) / float64(text)
	}
	inFigure := e.ancestors[i]&inFig != 0

	remove := (!inFigure && img > 1 && float64(p)/float64(img) < 0.5) ||
		(!isList && li > p) ||
		(input > p/3) ||
		(!isList && !inFigure && headingDensity < 0.9 && text < 25 && (img == 0 || img > 2) && density > 0) ||
		(!isList && weight < 25 && density > 0.2) ||
		(weight >= 25 && density > 0.5) ||
		(embed == 1 && text < 75 || embed > 1) ||
		(img == 0 && textDensity == 0)

	// a list of images stays: every item holds one image
	if remove && isList && int(s.li) == img && img > 0 {
		return false
	}
	return remove
}

// isDataTable is Readability's _markDataTables: a table of data, not of the layout of the page.
func (e *articleExtractor) isDataTable(i int, s *articleStats) bool {
	if e.has(i, attrPresentation) || e.tableHints[i]&tableNotData != 0 {
		return false
	}
	if e.tableHints[i]&tableSummary != 0 || s.dataHints {
		return true
	}
	if s.tables > 0 {
		return false // a table with tables in it is the layout of a page
	}
	rows, columns := s.tr, s.maxCells
	if rows == 1 || columns == 1 {
		return false
	}
	if rows >= 10 || columns > 4 {
		return true
	}
	return rows*columns > 10
}

func (e *articleExtractor) inDataTable(i int) bool {
	for p := e.parentOf(i); p >= 0; p = e.parentOf(p) {
		if e.dataTables[p] {
			return true
		}
	}
	return false
}

func (e *articleExtractor) language() string {
	for i := range e.count {
		if e.nodes[i].key == int16(TagHtml) {
			return netTrim(e.nodes[i].Attr("lang"))
		}
	}
	return ""
}

// textSimilarity is how much of b is in a, by words: 1 when every word of b is in a.
func textSimilarity(a, b string) float64 {
	tokensA := make(map[string]struct{})
	for _, t := range netWords(netToLower(a)) {
		tokensA[t] = struct{}{}
	}
	tokensB := netWords(netToLower(b))
	if len(tokensA) == 0 || len(tokensB) == 0 {
		return 0
	}
	var unique []string
	for _, t := range tokensB {
		if _, ok := tokensA[t]; !ok {
			unique = append(unique, t)
		}
	}
	distance := float64(utf16Len(strings.Join(unique, " "))) / float64(utf16Len(strings.Join(tokensB, " ")))
	return 1 - distance
}
