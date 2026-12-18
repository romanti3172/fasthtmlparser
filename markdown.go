package fasthtmlparser

import (
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
	"unsafe"
)

// HTML → Markdown (CommonMark with the GitHub tables, strikethrough and task lists) in one pass over the tag list:
// a port of MarkdownConverter of z3l.FastHtmlParser, with the same output byte for byte.
//
// The tags are read as the parser recorded them, in document order; the text is what the source has between them.
// Elements that end with something (a block, a list item, "**") are kept on a stack of frames, by their position
// in the source; all others (span, font, custom tags) need nothing: their end tags are skipped as markup in the text.
// What is written before a piece of content (a line break, a blank line, the indent of a list, its marker, "**")
// is only noted and written when the content comes, so empty elements give nothing and no line ends with a space.
// The time and the size of the result grow linearly with the page on any markup.
//
// Positions are byte offsets, as everywhere in this port. Where the .NET version looks at one UTF-16 char
// (the char before "**", the char after "_"), this one looks at one rune and treats a rune outside the BMP
// as the surrogate .NET sees there: punctuation for the rules of emphasis, never a letter.

// MarkdownOptions says what Markdown keeps of a page besides its text. The zero value is the default:
// links and images are written.
type MarkdownOptions struct {
	// NoLinks writes links as their text instead of [text](address).
	NoLinks bool
	// NoImages leaves images out instead of writing them as ![alt](address).
	NoImages bool
}

// Markdown returns the whole document as Markdown: headings, lists, links, images, tables, code blocks, quotes and
// emphasis (CommonMark with the GitHub tables, strikethrough and task lists).
//
//   - Only what a browser shows is text: head, script, style, noscript, template, comments, svg and form controls
//     are left out.
//   - Whitespace is collapsed as a browser collapses it; lines end with LF, and the result has no line break
//     at its start or end.
//   - Text is escaped only where Markdown would read it as its own: snake_case, 2 * 3 and [1] stay as they are,
//     *text* or a line that starts with # or 1. get a backslash.
//   - Links and images are absolute when the document has a page URL (ParseWithURL), as Href and Src give them;
//     a link without an address, with "#" or with a script is written as its text. Lazy images (data-src,
//     data-lazy-src, data-original) are written with their real address.
//   - A table of data is written as a table (colspan and rowspan as empty cells, an empty heading row when it has
//     none); a table used for the layout of a page as the blocks in its cells.
//
// The conversion reads the tags as the parser recorded them and makes no object per tag; its time grows linearly
// with the size of the page on any markup. A nil document gives "".
func (d *Document) Markdown() string { return d.MarkdownWith(MarkdownOptions{}) }

// MarkdownWith is Markdown with options.
func (d *Document) MarkdownWith(options MarkdownOptions) string {
	if d == nil {
		return ""
	}
	return markdownOf(d, 0, -1, 0, len(d.source)-1, options)
}

// Markdown returns the tag as Markdown: the tag itself with its content, so a heading gives "## Title", a link
// "[text](address)", a table a table. "" for a nil tag and when nothing in it is shown. See Document.Markdown.
func (n *Node) Markdown() string { return n.MarkdownWith(MarkdownOptions{}) }

// MarkdownWith is Markdown with options.
func (n *Node) MarkdownWith(options MarkdownOptions) string {
	if n == nil {
		return ""
	}
	return markdownOf(n.doc, int(n.index), int(n.index), int(n.start), int(n.end), options)
}

// HTMLToMarkdown converts HTML to Markdown; see Document.Markdown. To make the links absolute, parse the page
// with its URL and call Markdown on the document: ParseWithURL(html, url).Markdown().
func HTMLToMarkdown(html string) string { return HTMLToMarkdownWith(html, MarkdownOptions{}) }

// HTMLToMarkdownWith is HTMLToMarkdown with options.
func HTMLToMarkdownWith(html string, options MarkdownOptions) string {
	if html == "" {
		return ""
	}
	return Parse(html).MarkdownWith(options)
}

// ----- what a tag is in Markdown -----

type mdKind uint8

const (
	mdInline  mdKind = iota // span, font, label, custom tags, ...: only its content counts
	mdSkip                  // script, style, head, svg, select, ...: nothing of it is text of the page
	mdBlock                 // div, p, section, ...: a paragraph of its own
	mdHeading               // h1-h6

	// inline pairs, in this order (see the wrappers)
	mdStrong
	mdEm
	mdDel
	mdSub
	mdSup
	mdQuote
	mdLink

	mdImage
	mdCode // code, kbd, samp, tt
	mdPre  // pre, listing, xmp, plaintext
	mdBr
	mdHr
	mdList // ul, menu, dir
	mdOrderedList
	mdListItem
	mdBlockquote
	mdTerm       // dt
	mdDefinition // dd
	mdTable
	mdTableRow
	mdTableCell // td, th
	mdTablePart // thead, tbody, tfoot
	mdCaption
	mdInput
)

var mdKinds = func() (kinds [tagCount]mdKind) {
	set := func(kind mdKind, tags ...Tag) {
		for _, t := range tags {
			kinds[t] = kind
		}
	}
	set(mdSkip,
		// not shown by a browser
		TagHead, TagTitle, TagScript, TagStyle, TagNoscript, TagTemplate,
		TagNoframes, TagNoembed, TagComment, TagDoctype, TagXmlDeclaration,
		TagMeta, TagLink, TagBase, TagBasefont, TagBgsound, TagParam,
		TagSource, TagTrack, TagCol, TagColgroup, TagDatalist, TagWbr,
		TagArea, TagMap, TagFrame, TagFrameset, TagNextid, TagSpacer,
		// shown, but not as text: pictures, players, form controls
		TagSvg, TagCanvas, TagIframe, TagEmbed, TagObject, TagApplet,
		TagAudio, TagVideo, TagSelect, TagOption, TagOptgroup, TagTextarea,
		TagKeygen, TagIsindex, TagProgress, TagMeter)
	set(mdBlock,
		TagHtml, TagBody, TagP, TagDiv, TagSection, TagArticle, TagAside,
		TagNav, TagHeader, TagFooter, TagMain, TagAddress, TagFigure,
		TagFigcaption, TagForm, TagFieldset, TagLegend, TagDetails, TagSummary,
		TagDialog, TagDl, TagHgroup, TagSearch, TagCenter, TagMarquee,
		TagMulticol)
	set(mdHeading, TagH1, TagH2, TagH3, TagH4, TagH5, TagH6)
	set(mdStrong, TagStrong, TagB)
	set(mdEm, TagEm, TagI, TagCite, TagDfn, TagVar)
	set(mdDel, TagDel, TagS, TagStrike)
	set(mdSub, TagSub)
	set(mdSup, TagSup)
	set(mdQuote, TagQ)
	set(mdLink, TagA)
	set(mdImage, TagImg)
	set(mdCode, TagCode, TagKbd, TagSamp, TagTt)
	set(mdPre, TagPre, TagListing, TagXmp, TagPlaintext)
	set(mdBr, TagBr)
	set(mdHr, TagHr)
	set(mdList, TagUl, TagMenu, TagDir)
	set(mdOrderedList, TagOl)
	set(mdListItem, TagLi)
	set(mdBlockquote, TagBlockquote)
	set(mdTerm, TagDt)
	set(mdDefinition, TagDd)
	set(mdTable, TagTable)
	set(mdTableRow, TagTr)
	set(mdTableCell, TagTd, TagTh)
	set(mdTablePart, TagThead, TagTbody, TagTfoot)
	set(mdCaption, TagCaption)
	set(mdInput, TagInput)
	return
}()

// ----- the converter -----

type mdFrame struct {
	end      int // the last byte of the element
	innerEnd int // the last byte of its content
	kind     mdKind
	a, b, c  int // what its kind needs: a list its next number (-1: bullets), the list around it, its marker
}

type mdPrefix struct {
	width  int  // of a list item: its indent; 0: a quote, "> "
	marker int  // the marker that takes the place of the indent on the first line; 0 when it is written
	other  bool // "*" and "1)" in place of "-" and "1.": the list comes right after another one of its kind
}

type mdWrapper struct {
	kind   mdKind
	opened bool // its start is written
}

type mdTableState struct {
	end       int  // the last byte of the table
	columns   int  // of its widest row
	rows      int  // rows written
	column    int  // in the open row: where the next cell goes
	rowEnd    int  // the last byte of the open row
	rowOpen   bool //
	headerRow bool // the first row is the heading row
	spans     bool // a cell has a colspan or a rowspan
}

// What separates the next content from what is written, in rising order.
const (
	mdNone  = 0
	mdHard  = 1 // <br>: a line break inside a paragraph
	mdLine  = 2 // the next line: a list item, a table row
	mdBlank = 3 // a blank line: the next block
)

const (
	mdMaxListNumber = 999_999_999 // CommonMark: at most nine digits

	// Deeper lists and quotes are not indented any more: every line of a page starts with at most this much,
	// whatever the page nests (32 lists numbered from 999,999,999 would put 352 chars before every line).
	mdMaxPrefixDepth = 32
	mdMaxPrefixWidth = 64

	mdMarkerBullet     = 1
	mdMarkerDefinition = 2
	mdMarkerNumber     = 3 // + the number

	// What makes "**" before or after it count as emphasis where the text alone would not; nothing of it is shown.
	mdEmptyComment = "<!---->"
)

type mdConverter struct {
	// the page
	doc           *Document
	nodes         []Node
	src           string
	links, images bool
	pageRead      bool
	pageSite      string // "https://example.com": what a link that starts with "/" is put after
	pageFolder    string // "https://example.com/dir/": the same for a link that starts with a name
	hasSite       bool
	hasFolder     bool

	// the result, and text taken out of markup on its way there (a piece of text, the content of <code> or <pre>)
	buf     []byte
	scratch []byte

	// the open elements
	frames          []mdFrame
	listFrame       int // the innermost open list, or -1
	lastListEnd     int // the length of the result when the last list ended: nothing is written since if it is the same
	lastListDepth   int // the prefixes around that list
	lastListOrdered bool
	lastListOther   bool // it had the other marker

	// what is written before the next content
	brk            int
	breakDepth     int  // how many of the prefixes the blank line keeps: those of the outermost block that asked for it
	pendingSpace   bool // whitespace seen: one space before the next text
	lineEmpty      bool // nothing is written on the line (in the table cell) yet: no space goes there
	blockStart     bool // the next char is where Markdown looks for "#", "-", "1." and the like
	headingPending int  // the level of a heading whose "## " is not written yet
	headingStart   int  // where the text of the heading starts in the result
	inHeading      bool

	// the prefixes of the lines: lists and quotes
	prefixes       [mdMaxPrefixDepth]mdPrefix
	prefixCount    int
	prefixWidth    int // the chars they put before every line
	markerPending  int // markers not written yet
	cellPrefixBase int // the prefixes from here on are of lists inside the open table cell

	// The open inline pairs, outermost first. A pair starts with the first content inside it and ends with its element,
	// or before a block ends (then it starts again with the next content): the written ones are always the outer ones.
	wraps             [8]mdWrapper
	wrapCount         int
	wrapsOpened       int
	wrapsToOpen       int
	active            int    // a bit per kind: <b><b>x</b></b> is one pair
	lastClose         mdKind // the "**", "*" or "~~" written last, to join it with the same one starting right after
	lastClosePosition int
	linkDepth         int    // inside the text of a link or of an image: brackets are escaped
	bracket           int    // where the last plain ']' is in the result
	closeRisk         int    // 1: the "**", "*" or "~~" written last comes after a punctuation char, see beginContentSlow
	closePosition     int    // where that marker ends in the result
	closeMarker       byte   // its char
	linkURL           string // of the open link
	linkPrefix        string // what its address is put after, see resolveURL
	titleStart        int    // its title in the source
	titleLength       int

	// One table at a time: a table with a table inside is not written as a table.
	table        mdTableState
	inTable      bool
	gap          bool // in a table, outside its cells: nothing there is text of the table
	cellDepth    int  // 1 inside a cell
	covered      []int
	coveredCount int

	// The cells that may still be written without content, to make the rows of a table even. A row of 1000 columns
	// (colspan="1000") above 50,000 short rows would otherwise make megabytes of "|  |" out of a small page.
	// Set from the length of the HTML in UTF-16 code units, as .NET counts it, when the first table is read.
	padBudget    int64
	padBudgetSet bool
	from, to     int // the HTML converted
}

var mdPool = sync.Pool{New: func() any { return new(mdConverter) }}

// markdownOf: the Markdown of source[start..end]; first is the first tag that starts in it, root the tag that was
// asked for, or -1.
func markdownOf(doc *Document, first, root, start, end int, options MarkdownOptions) string {
	if end >= len(doc.source) {
		end = len(doc.source) - 1
	}
	if start > end {
		return ""
	}

	c := mdPool.Get().(*mdConverter)
	buf, scratch, frames, covered := c.buf, c.scratch, c.frames, c.covered
	*c = mdConverter{
		doc:         doc,
		nodes:       doc.nodes,
		src:         doc.source,
		links:       !options.NoLinks,
		images:      !options.NoImages,
		buf:         buf[:0],
		scratch:     scratch[:0],
		frames:      frames[:0],
		covered:     covered[:0],
		listFrame:   -1,
		lastListEnd: -1,
		breakDepth:  int(^uint(0) >> 1),
		bracket:     -2,
		lineEmpty:   true,
		blockStart:  true,
		from:        start,
		to:          end,
	}
	if want := max(256, (end-start+1)/2); cap(c.buf) < want {
		c.buf = make([]byte, 0, want)
	}

	c.run(first, root, start, end)
	result := string(c.buf)

	// keep the buffers for the next conversion, unless they grew big
	c.doc, c.nodes, c.src = nil, nil, ""
	if cap(c.buf) > 1<<20 {
		c.buf = nil
	}
	if cap(c.scratch) > 1<<20 {
		c.scratch = nil
	}
	if cap(c.frames) > 1<<14 {
		c.frames = nil
	}
	if cap(c.covered) > 1<<16 {
		c.covered = nil
	}
	mdPool.Put(c)
	return result
}

func (c *mdConverter) push(n *Node, kind mdKind, a, b, cc int) {
	c.frames = append(c.frames, mdFrame{end: int(n.end), innerEnd: int(n.innerEnd), kind: kind, a: a, b: b, c: cc})
}

func (c *mdConverter) run(first, root, start, end int) {
	nodes := c.nodes
	count := len(nodes)
	pos := start // the source is written up to here

	for i := first; i < count; i++ {
		node := &nodes[i]
		tagStart := int(node.start)
		if tagStart > end {
			break
		}

		for len(c.frames) > 0 && c.frames[len(c.frames)-1].end < tagStart {
			pos = c.closeFrame(pos)
		}
		c.text(pos, tagStart)

		// a tag without an end (<br>, <img>, a comment) has no content
		container := node.innerStart > 0 && node.innerEnd > 0
		if container {
			pos = int(node.innerStart)
		} else {
			pos = int(node.end) + 1
		}

		key := node.key
		if key < 0 {
			continue // a custom tag: only its content counts
		}
		kind := mdKinds[key]
		if kind == mdInline {
			continue
		}

		if c.inTable && c.table.rowOpen && c.cellDepth == 0 && tagStart > c.table.rowEnd {
			c.endRow()
		}

		if c.openTag(i, node, kind, container, i == root) {
			// written as a whole, or left out: the tags inside it are passed over
			nodeEnd := node.end
			pos = int(nodeEnd) + 1
			for i+1 < count && nodes[i+1].start <= nodeEnd {
				i++
			}
		}
	}

	for len(c.frames) > 0 {
		pos = c.closeFrame(pos)
	}
	c.text(pos, end+1)
}

// openTag returns true when the element is done with: its content is not to be read as tags and text.
func (c *mdConverter) openTag(index int, node *Node, kind mdKind, container, isRoot bool) bool {
	if c.gap {
		// Between the cells of a table only the parts of the table count, and what is wrapped around them (<b>, <a>).
		switch kind {
		case mdTable, mdTableRow, mdTableCell, mdTablePart, mdCaption,
			mdStrong, mdEm, mdDel, mdSub, mdSup, mdQuote, mdLink:
		case mdSkip, mdCode, mdPre:
			return true
		default:
			return false
		}
	}

	switch kind {
	case mdSkip:
		return !isRoot // asked for directly (title.Markdown()), it still gives its text

	case mdBlock:
		c.breakTo(mdBlank)
		if container {
			c.push(node, mdBlock, 0, 0, 0)
		}
		return false

	case mdHeading:
		c.breakTo(mdBlank)
		if !container {
			return false
		}
		if c.inHeading || c.cellDepth > 0 {
			c.push(node, mdBlock, 0, 0, 0)
			return false
		}
		c.inHeading = true
		c.headingPending = int(node.key) - int(TagH1) + 1
		c.push(node, mdHeading, 0, 0, 0)
		return false

	case mdStrong, mdEm, mdDel, mdSub, mdSup, mdQuote:
		if container && c.activate(kind) {
			c.push(node, kind, 0, 0, 0)
		}
		return false

	case mdLink:
		// a link inside a link is its text
		if container && c.links && c.active&mdBit(mdLink) == 0 && c.readLink(node) && c.activate(mdLink) {
			c.push(node, mdLink, 0, 0, 0)
		}
		return false

	case mdImage:
		if c.images {
			c.writeImage(node)
		}
		return false

	case mdCode:
		if !container {
			return false
		}
		c.writeCode(node)
		return true

	case mdPre:
		if !container {
			return false
		}
		if c.inHeading || c.cellDepth > 0 {
			// one line there: a code span, set apart as a block is
			c.breakTo(mdBlank)
			c.writeCode(node)
			c.breakTo(mdBlank)
		} else {
			c.writePre(index, node)
		}
		return true

	case mdBr:
		c.breakTo(mdHard)
		return false

	case mdHr:
		c.breakTo(mdBlank)
		if c.inHeading || c.cellDepth > 0 {
			return false // no rule in one line: what it separates is set apart
		}
		c.startLine()
		c.buf = append(c.buf, "---"...)
		c.lineEmpty = false
		c.blockStart = false
		c.breakTo(mdBlank)
		return false

	case mdList, mdOrderedList:
		// a list in a list item follows its text on the next line; any other list is a block of its own
		if c.prefixCount > 0 && c.prefixes[c.prefixCount-1].width != 0 {
			c.breakTo(mdLine)
		} else {
			c.breakTo(mdBlank)
		}
		if !container {
			return false
		}

		// Two lists of one kind with nothing between them would be read as one list:
		// the second one gets the other marker ("*" for "-", "1)" for "1.").
		ordered := kind == mdOrderedList
		other := c.lastListEnd == len(c.buf) && c.lastListOrdered == ordered && c.lastListDepth == c.prefixCount && !c.lastListOther

		start := -1
		if ordered {
			start = c.readStart(node)
		}
		otherFlag := 0
		if other {
			otherFlag = 1
		}
		c.push(node, mdList, start, c.listFrame, otherFlag)
		c.listFrame = len(c.frames) - 1
		return false

	case mdListItem:
		c.breakTo(mdLine)
		c.lastListEnd = -1
		if !container {
			return false
		}

		marker, width := mdMarkerBullet, 2
		other := false
		if c.listFrame >= 0 {
			list := &c.frames[c.listFrame]
			other = list.c != 0
			if list.a >= 0 {
				marker = mdMarkerNumber + list.a
				width = mdDigits(list.a) + 2
				if list.a < mdMaxListNumber {
					list.a++
				}
			}
		}

		if !c.canIndent(width) {
			c.push(node, mdListItem, 0, 0, 0)
			return false
		}

		c.pushPrefix(width, marker, other)
		c.push(node, mdListItem, 1, 0, 0)
		return false

	case mdBlockquote:
		c.breakTo(mdBlank)
		if !container {
			return false
		}
		if !c.canIndent(2) || c.inHeading || c.cellDepth > 0 {
			c.push(node, mdBlock, 0, 0, 0)
			return false
		}
		c.pushPrefix(0, 0, false)
		c.push(node, mdBlockquote, 0, 0, 0)
		return false

	case mdTerm:
		c.breakTo(mdBlank)
		if container {
			c.push(node, mdTerm, 0, 0, 0)
		}
		return false

	case mdDefinition:
		c.breakTo(mdLine)
		if !container {
			return false
		}
		if !c.canIndent(2) {
			c.push(node, mdListItem, 0, 0, 0)
			return false
		}
		c.pushPrefix(2, mdMarkerDefinition, false)
		c.push(node, mdListItem, 1, 0, 0)
		return false

	case mdInput:
		c.writeCheckbox(node)
		return false

	case mdTable:
		c.openTable(index, node, container)
		return false

	case mdTableRow:
		c.openRow(node, container)
		return false

	case mdTableCell:
		c.openCell(node, container)
		return false

	case mdCaption:
		return c.openCaption(node, container)

	default: // thead, tbody, tfoot
		return false
	}
}

// closeFrame ends the innermost open element; returns the position after it.
func (c *mdConverter) closeFrame(pos int) int {
	frame := c.frames[len(c.frames)-1]
	c.frames = c.frames[:len(c.frames)-1]
	c.text(pos, frame.innerEnd+1)

	switch frame.kind {
	case mdBlock:
		c.breakTo(mdBlank)

	case mdHeading:
		written := c.headingPending == 0
		c.inHeading = false
		c.headingPending = 0
		c.pendingSpace = false
		c.breakTo(mdBlank)
		if written {
			c.escapeHeadingEnd()
		}

	case mdStrong, mdEm, mdDel, mdSub, mdSup, mdQuote, mdLink:
		c.deactivate(frame.kind)

	case mdList:
		c.listFrame = frame.b
		c.lastListEnd = len(c.buf)
		c.lastListOrdered = frame.a >= 0
		c.lastListOther = frame.c != 0
		c.lastListDepth = c.prefixCount
		c.breakTo(mdBlank)

	case mdListItem:
		// A blank line asked for at the end of an item (</p></li>, </ul></li>) is not one between the items.
		if frame.a != 0 && c.popPrefix() && c.brk > mdLine {
			c.brk = mdLine
		}
		c.lastListEnd = -1 // a list in the next item is not a neighbour of the one that ended in this item
		c.breakTo(mdLine)

	case mdBlockquote:
		c.popPrefix()
		c.breakTo(mdBlank)

	case mdTerm:
		c.breakTo(mdLine)

	case mdTable:
		c.closeTable()

	case mdTableCell:
		c.closeCell(frame.a, frame.b)

	case mdCaption:
		c.breakTo(mdBlank)
		c.gap = true
	}

	return frame.end + 1
}

// ----- text -----

// bytesString: a view of b as a string, for text in the scratch buffer that is read before the buffer is used again.
func bytesString(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	return unsafe.String(&b[0], len(b))
}

// text writes the source text [from, to): what is between two tags.
func (c *mdConverter) text(from, to int) {
	if to > len(c.src) {
		to = len(c.src)
	}
	if to <= from || c.gap {
		return
	}

	t := c.src[from:to]
	if strings.IndexByte(t, '<') >= 0 || strings.IndexByte(t, '&') >= 0 {
		t = c.clean(t)
	}
	c.writeText(t)
}

// clean returns the text without what is left of the markup in it (end tags, a tag cut off by the next one) and
// with its character references decoded.
func (c *mdConverter) clean(text string) string {
	dst := c.scratch[:0]
	for i := 0; i < len(text); i++ {
		ch := text[i]
		if ch == '<' {
			if isMarkupStart(text, i) {
				closeAt := strings.IndexByte(text[i+1:], '>')
				if closeAt < 0 {
					break // an unfinished tag: the rest is markup
				}
				i += closeAt + 1
				continue
			}
		} else if ch == '&' {
			if consumed, value := decodeReference(text[i+1:]); consumed > 0 {
				dst = append(dst, value...)
				i += consumed
				continue
			}
		}
		dst = append(dst, ch)
	}
	c.scratch = dst
	return bytesString(dst)
}

// collectText returns the text of source[from..to) (in the scratch buffer): tags, comments and invisible content
// removed, character references decoded. Whitespace is collapsed and trimmed, or with preserve kept as written
// (line breaks as LF, <br> as a line break). raw: the content is text only, nothing in it is a tag or a reference.
func (c *mdConverter) collectText(from, to int, preserve, raw bool) string {
	if to > len(c.src) {
		to = len(c.src)
	}
	if to <= from {
		return ""
	}

	text := c.src[from:to]
	dst := c.scratch[:0]
	space := false

	for i := 0; i < len(text); i++ {
		ch := text[i]
		if ch == '<' && !raw && isMarkupStart(text, i) {
			if preserve && mdIsLineBreakTag(text, i) {
				dst = append(dst, '\n')
			}
			last := skipMarkup(text, i)
			if last < 0 {
				break
			}
			i = last
			continue
		}

		// what this char gives: itself, or a decoded reference
		var piece string
		if ch == '&' && !raw {
			if consumed, value := decodeReference(text[i+1:]); consumed > 0 {
				piece = value
				i += consumed
			}
		}
		if piece == "" {
			size := 1
			if ch >= utf8.RuneSelf {
				_, size = utf8.DecodeRuneInString(text[i:])
			}
			piece = text[i : i+size]
			i += size - 1
		}

		if preserve {
			if piece == "\r" {
				// CR LF and a lone CR are line breaks, as a browser reads the page
				if i+1 < len(text) && text[i+1] == '\n' {
					continue
				}
				piece = "\n"
			}
			dst = append(dst, piece...)
		} else if r, _ := utf8.DecodeRuneInString(piece); r <= ' ' || unicode.IsSpace(r) {
			space = len(dst) > 0
		} else {
			if space {
				dst = append(dst, ' ')
				space = false
			}
			dst = append(dst, piece...)
		}
	}

	c.scratch = dst
	return bytesString(dst)
}

// mdIsLineBreakTag reports whether the tag at i is a <br>.
func mdIsLineBreakTag(text string, i int) bool {
	if i+3 >= len(text) || text[i+1]|0x20 != 'b' || text[i+2]|0x20 != 'r' {
		return false
	}
	if c := text[i+3]; c == '>' || c == '/' {
		return true
	}
	space, _ := spaceAt(text, i+3)
	return space
}

// ----- attributes -----

// attribute returns the value of the first attribute with that name as written, or "".
func (c *mdConverter) attribute(n *Node, name string) string {
	s := attributeScanner(n)
	for {
		nameStart, nameLen, valueStart, valueLen, ok := s.next()
		if !ok {
			return ""
		}
		if mdEqualFold(c.src[nameStart:nameStart+nameLen], name) {
			if valueStart < 0 {
				return ""
			}
			return c.src[valueStart : valueStart+valueLen]
		}
	}
}

// mdEqualFold compares s with a lower-case ASCII name, ignoring the case of ASCII letters only.
func mdEqualFold(s, lower string) bool {
	if len(s) != len(lower) {
		return false
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch >= 'A' && ch <= 'Z' {
			ch |= 0x20
		}
		if ch != lower[i] {
			return false
		}
	}
	return true
}

func mdHasPrefixFold(s, lower string) bool {
	return len(s) >= len(lower) && mdEqualFold(s[:len(lower)], lower)
}

func mdDecoded(raw string) string {
	if needsDecoding(raw) {
		return decodeHTML(raw, true)
	}
	return raw
}

func mdTrimSpace(s string) string { return strings.TrimFunc(s, unicode.IsSpace) }

// readStart returns the number an ordered list starts with.
func (c *mdConverter) readStart(n *Node) int {
	value := mdTrimSpace(c.attribute(n, "start"))
	if value == "" || utf8.RuneCountInString(value) > 9 {
		return 1
	}
	start := 0
	for i := 0; i < len(value); i++ {
		ch := value[i]
		if ch < '0' || ch > '9' {
			return 1
		}
		start = start*10 + int(ch-'0')
	}
	return start
}

// ----- links and images -----

// readLink reads href and title of an <a>; false when it is not a link to write (no address, a script).
func (c *mdConverter) readLink(n *Node) bool {
	href := ""
	hasHref, hasTitle := false, false
	titleStart, titleLength := 0, 0

	s := attributeScanner(n)
	for {
		nameStart, nameLen, valueStart, valueLen, ok := s.next()
		if !ok {
			break
		}
		name := c.src[nameStart : nameStart+nameLen]
		switch nameLen {
		case 4:
			if hasHref || !mdEqualFold(name, "href") {
				continue
			}
			hasHref = true
			if valueStart >= 0 {
				href = c.src[valueStart : valueStart+valueLen]
			}
		case 5:
			if hasTitle || !mdEqualFold(name, "title") {
				continue
			}
			hasTitle = true
			if valueStart >= 0 {
				titleStart, titleLength = valueStart, valueLen
			}
		}
	}

	if !hasHref {
		return false
	}

	url, prefix := c.resolveURL(href)
	if !mdIsUsableURL(url) {
		return false
	}

	c.linkURL = url
	c.linkPrefix = prefix
	c.titleStart = titleStart
	c.titleLength = titleLength
	return true
}

// resolveURL returns the address as Href gives it: character references decoded and, when the page has a URL,
// made absolute: prefix, if there is one, followed by url. "" for an empty address and for "#".
func (c *mdConverter) resolveURL(raw string) (url, prefix string) {
	raw = mdTrimSpace(raw)
	if raw == "" || raw == "#" {
		return "", ""
	}

	decode := needsDecoding(raw)
	if !decode && (mdHasPrefixFold(raw, "http://") || mdHasPrefixFold(raw, "https://")) {
		return raw, "" // already what it would be resolved to
	}

	if !c.pageRead {
		c.readPage()
	}
	if c.doc.base == nil {
		if decode {
			return decodeHTML(raw, true), ""
		}
		return raw, ""
	}

	// Most links of a page are plain paths ("/catalogue/page-2.html", "item.html?id=5"): resolved, they are
	// the address of the site or of the folder of the page followed by the link as it is written.
	// Nothing is made for them; any other link is resolved as Href resolves it.
	if !decode && mdIsPlainPath(raw) {
		if raw[0] == '/' {
			if c.hasSite {
				return raw, c.pageSite
			}
		} else if c.hasFolder {
			return raw, c.pageFolder
		}
	}

	return correctLink(raw, c.doc.url, c.doc.base), ""
}

func (c *mdConverter) readPage() {
	c.pageRead = true
	if c.doc.base == nil {
		return
	}
	p := c.doc.pagePrefixesOf()
	c.pageSite, c.hasSite = p.site, p.hasSite
	c.pageFolder, c.hasFolder = p.folder, p.hasFolder
}

// pagePrefixes: what a plain path is put after to make it absolute: the address of the site for "/a/b"
// ("https://example.com"), of the folder of the page for "a/b" ("https://example.com/dir/").
type pagePrefixes struct {
	site, folder       string
	hasSite, hasFolder bool
}

// pagePrefixesOf resolves the prefixes once per document (a race only makes the same strings twice).
func (d *Document) pagePrefixesOf() *pagePrefixes {
	if p := d.prefixes.Load(); p != nil {
		return p
	}
	prefixOf := func(link string) (string, bool) {
		resolved := correctLink(link, d.url, d.base)
		if strings.HasSuffix(resolved, link) {
			return resolved[:len(resolved)-len(link)], true
		}
		return "", false
	}
	p := &pagePrefixes{}
	p.site, p.hasSite = prefixOf("/x")
	p.folder, p.hasFolder = prefixOf("x")
	d.prefixes.Store(p)
	return p
}

var mdPlainPathChars = func() (set [256]bool) {
	for _, ch := range []byte("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~/?=&#+,;") {
		set[ch] = true
	}
	return
}()

// mdIsPlainPath: a link that is made absolute by putting it after the address of the site or of the folder of the
// page: a path of plain chars with nothing to resolve in it (no "." or ".." names, no "//", no percent-escapes),
// that starts with "/" or with a name.
func mdIsPlainPath(link string) bool {
	first := link[0]
	if first == '/' {
		if len(link) > 1 && link[1] == '/' {
			return false
		}
	} else if !mdIsASCIILetterOrDigit(first) {
		return false
	}
	for i := 0; i < len(link); i++ {
		if !mdPlainPathChars[link[i]] {
			return false
		}
	}

	// a name that is or ends with a dot, an empty name, an empty query or fragment
	last := link[len(link)-1]
	return !strings.Contains(link, "/.") && !strings.Contains(link, "./") && !strings.Contains(link, "//") &&
		last != '.' && last != '?' && last != '#' &&
		!strings.Contains(link, ".?") && !strings.Contains(link, ".#")
}

func mdIsASCIILetterOrDigit(ch byte) bool {
	return ch >= '0' && ch <= '9' || ch|0x20 >= 'a' && ch|0x20 <= 'z'
}

// mdIsUsableURL: an address worth writing: not a script and not a file packed into the page.
func mdIsUsableURL(url string) bool {
	if url == "" {
		return false
	}

	// every scheme left out has a ':' among its first chars
	colon := strings.IndexByte(url[:min(len(url), 12)], ':')
	if colon < 0 {
		return true
	}
	scheme := url[:colon]
	return !mdEqualFold(scheme, "javascript") && !mdEqualFold(scheme, "vbscript") && !mdEqualFold(scheme, "data")
}

func (c *mdConverter) writeImage(n *Node) {
	src, lazy, alt, title := "", "", "", ""
	lazyRank := 0

	s := attributeScanner(n)
	for {
		nameStart, nameLen, valueStart, valueLen, ok := s.next()
		if !ok {
			break
		}
		if valueStart < 0 || valueLen == 0 {
			continue
		}
		name := c.src[nameStart : nameStart+nameLen]
		value := c.src[valueStart : valueStart+valueLen]
		switch nameLen {
		case 3:
			if src == "" && mdEqualFold(name, "src") {
				src = value
			} else if alt == "" && mdEqualFold(name, "alt") {
				alt = value
			}
		case 5:
			if title == "" && mdEqualFold(name, "title") {
				title = value
			}

		// Images loaded by a script when they scroll into view: the real address is in one of these,
		// and src, if there is one, is a placeholder.
		case 8:
			if lazyRank < 3 && mdEqualFold(name, "data-src") {
				lazy, lazyRank = value, 3
			}
		case 13:
			if lazyRank < 2 && mdEqualFold(name, "data-lazy-src") {
				lazy, lazyRank = value, 2
			} else if lazyRank < 1 && mdEqualFold(name, "data-original") {
				lazy, lazyRank = value, 1
			}
		}
	}

	url, prefix := c.resolveURL(lazy)
	if !mdIsUsableURL(url) {
		url, prefix = c.resolveURL(src)
		if !mdIsUsableURL(url) {
			return
		}
	}

	c.beginContent('!')
	c.buf = append(c.buf, "!["...)
	c.lineEmpty = false
	c.blockStart = false

	if text := mdTrimSpace(mdDecoded(alt)); text != "" {
		c.linkDepth++
		c.writeText(text)
		c.linkDepth--
		c.pendingSpace = false
	}

	c.buf = append(c.buf, "]("...)
	c.writeURL(prefix, url)
	if title != "" {
		c.writeTitle(title)
	}
	c.buf = append(c.buf, ')')
}

// writeCheckbox: a checkbox that starts a list item makes it a task: "- [x] done".
func (c *mdConverter) writeCheckbox(n *Node) {
	if c.prefixCount == 0 {
		return
	}
	if m := c.prefixes[c.prefixCount-1].marker; m == 0 || m == mdMarkerDefinition {
		return
	}

	isCheckbox, isChecked := false, false
	s := attributeScanner(n)
	for {
		nameStart, nameLen, valueStart, valueLen, ok := s.next()
		if !ok {
			break
		}
		name := c.src[nameStart : nameStart+nameLen]
		if nameLen == 4 && valueStart >= 0 && mdEqualFold(name, "type") {
			isCheckbox = mdEqualFold(mdTrimSpace(c.src[valueStart:valueStart+valueLen]), "checkbox")
		} else if nameLen == 7 && mdEqualFold(name, "checked") {
			isChecked = true
		}
	}

	if !isCheckbox {
		return
	}

	c.beginContent('[') // the marker of the item
	if isChecked {
		c.buf = append(c.buf, "[x]"...)
	} else {
		c.buf = append(c.buf, "[ ]"...)
	}
	c.lineEmpty = false
	c.blockStart = false
	c.pendingSpace = true
}

// ----- code -----

// writeCode: <code>, <kbd>, <samp>, <tt>: a code span.
func (c *mdConverter) writeCode(n *Node) {
	code := c.collectText(int(n.innerStart), int(n.innerEnd)+1, false, false)
	if code == "" {
		return
	}

	// the fence is one backtick longer than the longest run of them in the code
	fence := mdLongestRun(code, '`') + 1
	pad := code[0] == '`' || code[len(code)-1] == '`'

	c.beginContent('`')
	c.writeRepeat('`', fence)
	if pad {
		c.buf = append(c.buf, ' ')
	}

	if c.cellDepth > 0 && strings.IndexByte(code, '|') >= 0 {
		// a table is split into cells before its code spans are read
		for i := 0; i < len(code); i++ {
			if code[i] == '|' {
				c.buf = append(c.buf, '\\')
			}
			c.buf = append(c.buf, code[i])
		}
	} else {
		c.buf = append(c.buf, code...)
	}

	if pad {
		c.buf = append(c.buf, ' ')
	}
	c.writeRepeat('`', fence)
	c.lineEmpty = false
	c.blockStart = false
}

// writePre: <pre>: a fenced code block, with the language of class="language-…".
func (c *mdConverter) writePre(index int, n *Node) {
	// the content of <xmp> is text as written, with its tags and character references
	raw := n.key >= 0 && rawTextEnds[n.key] != ""
	code := c.collectText(int(n.innerStart), int(n.innerEnd)+1, true, raw)

	// a line break right after <pre> is not part of its text
	if strings.HasPrefix(code, "\n") {
		code = code[1:]
	}
	code = strings.TrimRightFunc(code, unicode.IsSpace)
	if code == "" {
		return
	}

	language := c.readLanguage(index, n)

	c.breakTo(mdBlank)
	c.startLine()

	fence := max(3, mdLongestRun(code, '`')+1)
	c.writeRepeat('`', fence)
	c.buf = append(c.buf, language...)

	for {
		lineEnd := strings.IndexByte(code, '\n')
		line := code
		if lineEnd >= 0 {
			line = code[:lineEnd]
		}

		c.newLine(line == "")
		c.buf = append(c.buf, line...)

		if lineEnd < 0 {
			break
		}
		code = code[lineEnd+1:]
	}

	c.newLine(false)
	c.writeRepeat('`', fence)
	c.lineEmpty = false
	c.blockStart = false
	c.breakTo(mdBlank)
}

// readLanguage: the language of a code block: class="language-x" or "lang-x" on the <pre> or on its <code>.
func (c *mdConverter) readLanguage(index int, n *Node) string {
	language := mdLanguageOf(c.attribute(n, "class"))
	if language != "" || index+1 >= len(c.nodes) {
		return language
	}

	child := &c.nodes[index+1]
	if child.start < n.end && child.key == int16(TagCode) {
		return mdLanguageOf(c.attribute(child, "class"))
	}
	return ""
}

var mdLanguageChars = func() (set [256]bool) {
	for _, ch := range []byte("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789+-#._") {
		set[ch] = true
	}
	return
}()

func mdLanguageOf(classes string) string {
	for classes != "" {
		classes = strings.TrimLeftFunc(classes, unicode.IsSpace)
		end := 0
		for end < len(classes) {
			if space, _ := spaceAt(classes, end); space {
				break
			}
			end++
		}

		name := classes[:end]
		classes = classes[end:]

		prefix := 0
		if mdHasPrefixFold(name, "language-") {
			prefix = 9
		} else if mdHasPrefixFold(name, "lang-") {
			prefix = 5
		}
		if prefix == 0 || len(name) == prefix || len(name) > prefix+32 {
			continue
		}

		name = name[prefix:]
		usable := true
		for i := 0; i < len(name); i++ {
			if !mdLanguageChars[name[i]] {
				usable = false
				break
			}
		}
		if usable {
			return name
		}
	}
	return ""
}

func mdLongestRun(text string, ch byte) int {
	longest := 0
	for i := strings.IndexByte(text, ch); i >= 0 && i < len(text); {
		run := 1
		for i+run < len(text) && text[i+run] == ch {
			run++
		}
		longest = max(longest, run)

		next := strings.IndexByte(text[i+run:], ch)
		if next < 0 {
			break
		}
		i += run + next
	}
	return longest
}

func mdDigits(number int) int {
	digits := 1
	for number >= 10 {
		number /= 10
		digits++
	}
	return digits
}
