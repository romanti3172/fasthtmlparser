package fasthtmlparser

import (
	"unicode"
	"unicode/utf8"
)

// Tables: a table of data is written as a GitHub table, any other one as the blocks in its cells.

func (c *mdConverter) openTable(index int, n *Node, container bool) {
	if c.inTable {
		return
	}

	c.breakTo(mdBlank)
	if !container {
		return
	}

	if c.inHeading || c.cellDepth > 0 || !c.scanTable(index, n) {
		c.push(n, mdBlock, 0, 0, 0)
		return
	}

	c.inTable = true
	c.gap = true
	c.push(n, mdTable, 0, 0, 0)
}

func (c *mdConverter) closeTable() {
	if c.table.rowOpen {
		c.endRow()
	}

	c.inTable = false
	c.gap = false
	c.clearCovered()
	c.breakTo(mdBlank)
}

func (c *mdConverter) openRow(n *Node, container bool) {
	if !c.inTable {
		c.breakTo(mdBlank)
		if container {
			c.push(n, mdBlock, 0, 0, 0)
		}
		return
	}

	if c.cellDepth > 0 {
		return
	}
	if c.table.rowOpen {
		c.endRow()
	}
	if container {
		c.beginRow(int(n.end))
	} else {
		c.beginRow(c.table.end)
	}
}

func (c *mdConverter) openCell(n *Node, container bool) {
	if !c.inTable {
		c.breakTo(mdBlank)
		if container {
			c.push(n, mdBlock, 0, 0, 0)
		}
		return
	}

	if c.cellDepth > 0 {
		c.pendingSpace = true
		return
	}

	if !c.table.rowOpen {
		c.beginRow(c.table.end) // a cell outside any <tr>
	}

	colspan, rowspan := 1, 1
	if c.table.spans {
		colspan, rowspan = c.readSpans(n)
	}

	// the columns a cell of a row above reaches down to
	free := c.firstFree(c.table.column)
	for ; c.table.column < free; c.table.column++ {
		c.buf = append(c.buf, "  |"...)
	}

	c.buf = append(c.buf, ' ')
	c.cellDepth = 1
	c.gap = false
	c.cellPrefixBase = c.prefixCount
	c.lineEmpty = true
	c.blockStart = false
	c.pendingSpace = false
	c.brk = mdNone

	if container {
		c.push(n, mdTableCell, colspan, rowspan, 0)
	} else {
		c.closeCell(colspan, rowspan)
	}
}

func (c *mdConverter) closeCell(colspan, rowspan int) {
	if c.wrapsOpened > 0 {
		c.closeWrappers()
	}
	c.pendingSpace = false
	c.brk = mdNone
	c.breakDepth = int(^uint(0) >> 1)

	c.buf = append(c.buf, " |"...)
	for i := 1; i < colspan; i++ {
		c.buf = append(c.buf, "  |"...)
	}

	if rowspan > 1 {
		c.cover(c.table.column, colspan, rowspan)
	}
	c.table.column += colspan

	c.cellDepth = 0
	c.gap = true
	c.lineEmpty = false
}

// openCaption: <caption>: a paragraph before the table.
func (c *mdConverter) openCaption(n *Node, container bool) bool {
	if !c.inTable {
		c.breakTo(mdBlank)
		if container {
			c.push(n, mdBlock, 0, 0, 0)
		}
		return false
	}

	if !container {
		return false
	}
	if c.cellDepth > 0 || c.table.rowOpen || c.table.rows > 0 {
		return true // no place for it after the rows
	}

	c.gap = false
	c.push(n, mdCaption, 0, 0, 0)
	return false
}

func (c *mdConverter) beginRow(rowEnd int) {
	if c.table.rows == 0 && !c.table.headerRow {
		// a Markdown table starts with a heading row: an empty one when the table has none
		c.startLine()
		c.writeCells(c.table.columns, "  |")
		c.newLine(false)
		c.writeCells(c.table.columns, " --- |")
		c.brk = mdLine
	}

	c.startLine()
	c.buf = append(c.buf, '|')
	c.table.rowOpen = true
	c.table.rowEnd = rowEnd
	c.table.column = 0
	c.lineEmpty = false
	c.blockStart = false
}

func (c *mdConverter) endRow() {
	// every row has all the columns
	for ; c.table.column < c.table.columns; c.table.column++ {
		c.buf = append(c.buf, "  |"...)
	}

	c.table.rowOpen = false
	c.uncoverRow(0)

	if c.table.rows == 0 && c.table.headerRow {
		c.newLine(false)
		c.writeCells(c.table.columns, " --- |")
	}

	c.table.rows++
	c.brk = mdLine
}

func (c *mdConverter) writeCells(count int, cell string) {
	c.buf = append(c.buf, '|')
	for i := 0; i < count; i++ {
		c.buf = append(c.buf, cell...)
	}
}

// ----- rowspan -----

// firstFree returns the first column from column on that no cell of a row above covers.
func (c *mdConverter) firstFree(column int) int {
	for column < c.coveredCount && c.covered[column] > 0 {
		column++
	}
	return column
}

// cover: a cell at column also takes the place of cells in the rows below.
func (c *mdConverter) cover(column, colspan, rowspan int) {
	end := column + colspan
	if end > c.coveredCount {
		for len(c.covered) < end {
			c.covered = append(c.covered, 0)
		}
		clear(c.covered[c.coveredCount:end])
		c.coveredCount = end
	}

	for i := column; i < end; i++ {
		c.covered[i] = rowspan
	}
}

// uncoverRow ends a row for the cells that reach down from it and from the rows above. Returns the width of the
// row: width, or more if a cell from above covers a column further to the right.
func (c *mdConverter) uncoverRow(width int) int {
	for i := 0; i < c.coveredCount; i++ {
		if c.covered[i] <= 0 {
			continue
		}
		if i >= width {
			width = i + 1
		}
		c.covered[i]--
	}
	return width
}

func (c *mdConverter) clearCovered() {
	clear(c.covered[:c.coveredCount])
	c.coveredCount = 0
}

func (c *mdConverter) readSpans(n *Node) (colspan, rowspan int) {
	colspan, rowspan = 1, 1

	s := attributeScanner(n)
	for {
		nameStart, nameLen, valueStart, valueLen, ok := s.next()
		if !ok {
			return
		}
		if nameLen != 7 || valueStart < 0 {
			continue
		}

		name := c.src[nameStart : nameStart+7]
		value := c.src[valueStart : valueStart+valueLen]

		// the limits of the HTML standard
		if mdEqualFold(name, "colspan") {
			colspan = mdParseSpan(value, 1000)
		} else if mdEqualFold(name, "rowspan") {
			rowspan = mdParseSpan(value, 65534)
		}
	}
}

func mdParseSpan(value string, limit int) int {
	for value != "" {
		r, size := utf8.DecodeRuneInString(value)
		if !unicode.IsSpace(r) {
			break
		}
		value = value[size:]
	}

	span := 0
	for i := 0; i < len(value); i++ {
		ch := value[i]
		if ch < '0' || ch > '9' {
			break
		}
		span = span*10 + int(ch-'0')
		if span > limit {
			return limit
		}
	}
	if span == 0 {
		return 1
	}
	return span
}

// ----- what kind of table -----

type mdTableScan struct {
	rows, columns, cells            int
	column, rowEnd, rowCells        int
	rowOpen, rowInHead, rowAllHeads bool
	headerRow, blocks, spans        bool
}

// scanTable reads the table once before it is written: how many columns it has, whether its first row is a heading
// row, and whether it is a table of data at all. Returns false for a table that is written as plain blocks:
// one with a table inside or with a single column (a page layout), one row of blocks, role="presentation".
// The rows and cells are counted exactly as they are written afterwards.
func (c *mdConverter) scanTable(index int, table *Node) bool {
	if !c.padBudgetSet {
		// as .NET counts the length of the HTML: in UTF-16 code units
		c.padBudget += 4*int64(mdUTF16Length(c.src[c.from:c.to+1])) + 4096
		c.padBudgetSet = true
	}

	nodes := c.nodes
	count := len(nodes)
	end := int(table.end)
	cellEnd := -1
	var scan mdTableScan

	for j := index + 1; j < count; j++ {
		node := &nodes[j]
		if int(node.start) > end {
			break
		}

		key := node.key
		if key < 0 {
			continue
		}
		kind := mdKinds[key]
		if kind == mdInline {
			continue
		}

		if scan.rowOpen && int(node.start) > scan.rowEnd && int(node.start) > cellEnd && !c.endScanRow(&scan) {
			c.clearCovered()
			return false
		}

		switch kind {
		case mdTable:
			c.clearCovered()
			return false

		case mdSkip:
			for j+1 < count && nodes[j+1].start <= node.end {
				j++
			}

		case mdTableRow:
			if int(node.start) < cellEnd {
				break
			}
			if scan.rowOpen && !c.endScanRow(&scan) {
				c.clearCovered()
				return false
			}

			if node.innerStart > 0 && node.innerEnd > 0 {
				mdBeginScanRow(&scan, int(node.end))
			} else {
				mdBeginScanRow(&scan, end)
			}
			scan.rowInHead = node.parent >= 0 && nodes[node.parent].key == int16(TagThead)

		case mdTableCell:
			if int(node.start) < cellEnd {
				break
			}
			if !scan.rowOpen {
				mdBeginScanRow(&scan, end)
			}

			colspan, rowspan := 1, 1
			if indexFold(c.src[node.start:openTagEnd(node)], "span") >= 0 {
				colspan, rowspan = c.readSpans(node)
				if colspan > 1 || rowspan > 1 {
					scan.spans = true
				}
			}

			scan.column = c.firstFree(scan.column)
			if rowspan > 1 {
				c.cover(scan.column, colspan, rowspan)
			}
			scan.column += colspan

			scan.cells++
			scan.rowCells++
			if key != int16(TagTh) {
				scan.rowAllHeads = false
			}
			cellEnd = int(node.end)

		case mdBlock, mdHeading, mdPre, mdHr, mdList, mdOrderedList, mdListItem, mdBlockquote, mdTerm, mdDefinition:
			if int(node.start) < cellEnd {
				scan.blocks = true
			}
		}
	}

	fits := !scan.rowOpen || c.endScanRow(&scan)
	c.clearCovered()

	if !fits || scan.columns < 2 || scan.rows == 1 && !scan.headerRow && scan.blocks {
		return false
	}

	role := mdTrimSpace(c.attribute(table, "role"))
	if mdEqualFold(role, "presentation") || mdEqualFold(role, "none") {
		return false
	}

	c.padBudget -= mdPaddingCost(&scan)

	c.table = mdTableState{end: end, columns: scan.columns, headerRow: scan.headerRow, spans: scan.spans}
	return true
}

func mdBeginScanRow(scan *mdTableScan, rowEnd int) {
	scan.rowOpen = true
	scan.rowEnd = rowEnd
	scan.column = 0
	scan.rowCells = 0
	scan.rowInHead = false
	scan.rowAllHeads = true
}

// endScanRow ends a row of the scan. False when the table already needs more padding than the page may get: the
// empty cells only grow from row to row, so it is written as blocks, and the scan stops here. Ending a row costs as
// many steps as the row is wide, which is never more than its cells and empty cells: stopping at the budget keeps
// the scan linear (a cell with a big colspan and rowspan above many rows made it quadratic).
func (c *mdConverter) endScanRow(scan *mdTableScan) bool {
	width := c.uncoverRow(scan.column)
	if width > scan.columns {
		scan.columns = width
	}

	// the heading row: the row of a <thead>, or a first row of <th> only
	if scan.rows == 0 {
		scan.headerRow = scan.rowInHead || scan.rowCells > 0 && scan.rowAllHeads
	}

	scan.rows++
	scan.rowOpen = false
	return mdPaddingCost(scan) <= c.padBudget
}

// mdPaddingCost: the chars the empty cells of the table and its delimiter row add to the Markdown.
func mdPaddingCost(scan *mdTableScan) int64 {
	empty := int64(scan.rows)*int64(scan.columns) - int64(scan.cells)
	return empty*3 + int64(scan.columns)*12
}

// mdUTF16Length: the length of s in UTF-16 code units.
func mdUTF16Length(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		b := s[i]
		switch {
		case b < 0x80 || b >= 0xC0 && b < 0xF0:
			n++ // ASCII, or the start of a 2- or 3-byte rune
		case b >= 0xF0:
			n += 2 // the start of a 4-byte rune: a surrogate pair
		}
	}
	return n
}
