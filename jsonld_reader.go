package fasthtmlparser

import (
	"strings"
)

// The JSON-LD blocks of a page (<script type="application/ld+json">) read into items: a port of Core/JsonLd/
// JsonLdReader.cs. A block is read as it is first; when that fails, the mistakes sites make are put right and it is
// read again.

// jsonLDMaxArrayDepth: how deep arrays and "@graph" are opened for the items at the top.
const jsonLDMaxArrayDepth = 8

// JSONLD returns the JSON-LD of the page: the items of its <script type="application/ld+json"> blocks, with the
// blocks that could not be read in Errors. Empty for a nil document. Parse the page with ParseWithURL to get
// absolute addresses from StructuredItem.GetURL.
func (d *Document) JSONLD() *StructuredData {
	if d == nil {
		return emptyStructuredData
	}
	data := &StructuredData{base: d.base}
	for i := range d.nodes {
		n := &d.nodes[i]
		if n.key != int16(TagScript) || n.innerStart <= 0 || n.innerEnd < n.innerStart {
			continue
		}
		if !isJSONLDType(n.Attr("type")) {
			continue
		}
		text := cleanJSONLD(d.source[n.innerStart : n.innerEnd+1])
		if text == "" {
			continue
		}
		values, err := readJSONLDValues(text, false)
		position := int(n.start)
		if err != nil {
			data.Errors = append(data.Errors, StructuredDataError{Source: SourceJSONLD, Position: position, Message: err.message})
		}
		for v := range values {
			data.addItems(&values[v], position, 0)
		}
	}
	return data
}

// ReadJSONLD parses the page and returns its JSON-LD (see Document.JSONLD); pageURL may be "".
func ReadJSONLD(html, pageURL string) *StructuredData {
	if html == "" {
		return emptyStructuredData
	}
	return ParseWithURL(html, pageURL).JSONLD()
}

// isJSONLDType: "application/ld+json", in any case, with spaces or with parameters after a ';'.
func isJSONLDType(t string) bool {
	if t == "" {
		return false
	}
	if i := strings.IndexByte(t, ';'); i >= 0 {
		t = t[:i]
	}
	return mdEqualFold(mdTrimSpace(t), "application/ld+json")
}

// cleanJSONLD: the block without what wraps the JSON: spaces, <!-- -->, CDATA, a trailing ';' or ','.
func cleanJSONLD(text string) string {
	for {
		length := len(text)
		text = mdTrimSpace(text)
		text = strings.TrimPrefix(text, "<!--")
		text = strings.TrimSuffix(text, "-->")
		text = strings.TrimPrefix(text, "<![CDATA[")
		text = strings.TrimSuffix(text, "]]>")
		// "//<![CDATA[" and "//]]>" are comments, which the reader skips
		text = strings.TrimRight(text, " \t\r\n;,")
		if len(text) == length {
			return text
		}
	}
}

// readJSONLDValues: the values of the block; when it cannot be read, those read before the mistake and the error.
func readJSONLDValues(text string, decoded bool) ([]JSONValue, *jsonError) {
	values, err := readJSONValues(text, nil)
	if err == nil {
		return values, nil
	}

	// raw line breaks and tabs in strings, \' and other escapes JSON does not have
	partial := values
	repaired, changed := repairJSON(text)
	if changed {
		second, err2 := readJSONValues(repaired, nil)
		if err2 == nil {
			return second, nil
		}
		if len(second) > len(partial) {
			partial = second
		}
	}

	// {...},{...}: objects with commas between them, as if in an array
	if text[0] == '{' {
		inner := text
		if changed {
			inner = repaired
		}
		if third, err3 := readJSONValues("["+inner+"]", nil); err3 == nil {
			return third, nil
		}
	}

	// the whole block escaped as HTML: {&quot;@type&quot;:&quot;Product&quot;}
	if !decoded && len(partial) == 0 && (strings.Contains(text, "&quot;") || strings.Contains(text, "&#34;")) {
		fourth, err4 := readJSONLDValues(cleanJSONLD(decodeHTML(text, false)), true)
		if err4 == nil {
			return fourth, nil
		}
		if len(fourth) > 0 {
			partial = fourth
		}
	}
	return partial, err
}

// repairJSON puts right what breaks JSON inside strings: control chars (a line break, a tab) escaped, \' made a
// plain quote, a backslash before a char that is no escape made a backslash of its own. false when there was
// nothing to change.
func repairJSON(text string) (string, bool) {
	var b []byte
	inString, changed := false, false
	start := 0 // the text from start on is not in b yet
	flush := func(i int, s string) {
		if b == nil {
			b = make([]byte, 0, len(text)+16)
		}
		b = append(b, text[start:i]...)
		b = append(b, s...)
	}

	for i := 0; i < len(text); i++ {
		c := text[i]
		if !inString {
			if c == '"' {
				inString = true
			}
			continue
		}
		switch {
		case c == '"':
			inString = false
		case c == '\\':
			var next byte
			if i+1 < len(text) {
				next = text[i+1]
			}
			switch {
			case next == '"' || next == '\\' || next == '/' || next == 'b' || next == 'f' || next == 'n' || next == 'r' || next == 't':
				i++
			case next == 'u' && i+5 < len(text) && isHexString(text[i+2:i+6]):
				i += 5
			case next == '\'':
				flush(i, "'")
				i++
				start = i + 1
				changed = true
			default:
				flush(i, `\\`)
				start = i + 1
				changed = true
			}
		case c < ' ':
			switch c {
			case '\n':
				flush(i, `\n`)
			case '\r':
				flush(i, `\r`)
			case '\t':
				flush(i, `\t`)
			default:
				flush(i, string([]byte{'\\', 'u', '0', '0', "0123456789abcdef"[c>>4], "0123456789abcdef"[c&15]}))
			}
			start = i + 1
			changed = true
		}
	}
	if !changed {
		return "", false
	}
	b = append(b, text[start:]...)
	return string(b), true
}

func isHexString(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isHex(s[i]) {
			return false
		}
	}
	return true
}

// addItems adds the items of a value: an object (or the items of its "@graph"), the objects of an array.
func (d *StructuredData) addItems(v *JSONValue, position, depth int) {
	switch v.Kind {
	case JSONArray:
		if depth >= jsonLDMaxArrayDepth {
			return
		}
		for i := range v.Items {
			d.addItems(&v.Items[i], position, depth+1)
		}
		return
	case JSONObject:
	default:
		return
	}

	if graph := v.Get("@graph"); graph != nil {
		// the object itself only when it is an item too: {"@context":...,"@graph":[...]} is not
		if v.Has("@type") {
			d.Items = append(d.Items, d.newItem(v, SourceJSONLD, position))
		}
		if depth < jsonLDMaxArrayDepth {
			d.addItems(graph, position, depth+1)
		}
		return
	}

	for _, m := range v.Members {
		if m.Name != "@context" {
			d.Items = append(d.Items, d.newItem(v, SourceJSONLD, position))
			return
		}
	}
}
