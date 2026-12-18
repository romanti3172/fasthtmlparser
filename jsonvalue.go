package fasthtmlparser

import (
	"strings"
	"unicode/utf8"
)

// JSONKind is the kind of a JSONValue.
type JSONKind uint8

// The kinds of JSON values.
const (
	JSONNull JSONKind = iota
	JSONFalse
	JSONTrue
	JSONNumber
	JSONString
	JSONArray
	JSONObject
)

// JSONValue is a JSON value as a page wrote it: the properties of an object in their order, a property written twice
// kept twice, numbers as their text ("1.50", "1e3"). It is what StructuredItem.Value holds; read it through the
// getters of StructuredItem, which take the different ways sites write one thing.
type JSONValue struct {
	Kind    JSONKind
	Text    string       // JSONString: the text, escapes decoded; JSONNumber: the number as written
	Items   []JSONValue  // JSONArray: the values
	Members []JSONMember // JSONObject: the properties, in order
}

// JSONMember is a property of a JSON object.
type JSONMember struct {
	Name  string
	Value JSONValue
}

// Get returns the value of the property of an object; when the object has it more than once, the last one (as
// System.Text.Json does). Nil when v is not an object or has no such property.
func (v *JSONValue) Get(name string) *JSONValue {
	if v == nil || v.Kind != JSONObject {
		return nil
	}
	for i := len(v.Members) - 1; i >= 0; i-- {
		if v.Members[i].Name == name {
			return &v.Members[i].Value
		}
	}
	return nil
}

// Has reports whether v is an object with the property.
func (v *JSONValue) Has(name string) bool { return v.Get(name) != nil }

// MarshalJSON writes the value as JSON: no white space, properties in order (repeated ones too), numbers as
// written. Comments and trailing commas of the page are not kept.
func (v *JSONValue) MarshalJSON() ([]byte, error) {
	return v.appendJSON(nil), nil
}

// String returns the value as JSON (see MarshalJSON).
func (v *JSONValue) String() string {
	if v == nil {
		return "null"
	}
	return string(v.appendJSON(nil))
}

func (v *JSONValue) appendJSON(b []byte) []byte {
	if v == nil {
		return append(b, "null"...)
	}
	switch v.Kind {
	case JSONFalse:
		return append(b, "false"...)
	case JSONTrue:
		return append(b, "true"...)
	case JSONNumber:
		return append(b, v.Text...)
	case JSONString:
		return appendJSONString(b, v.Text)
	case JSONArray:
		b = append(b, '[')
		for i := range v.Items {
			if i > 0 {
				b = append(b, ',')
			}
			b = v.Items[i].appendJSON(b)
		}
		return append(b, ']')
	case JSONObject:
		b = append(b, '{')
		for i := range v.Members {
			if i > 0 {
				b = append(b, ',')
			}
			b = appendJSONString(b, v.Members[i].Name)
			b = append(b, ':')
			b = v.Members[i].Value.appendJSON(b)
		}
		return append(b, '}')
	}
	return append(b, "null"...)
}

// appendJSONString writes s quoted: '"', '\' and control chars escaped, invalid UTF-8 as U+FFFD, the rest as is.
func appendJSONString(b []byte, s string) []byte {
	b = append(b, '"')
	start := 0
	for i := 0; i < len(s); {
		c := s[i]
		if c >= 0x80 {
			r, size := utf8.DecodeRuneInString(s[i:])
			if r == utf8.RuneError && size == 1 {
				b = append(b, s[start:i]...)
				b = append(b, "�"...)
				i++
				start = i
				continue
			}
			i += size
			continue
		}
		if c >= 0x20 && c != '"' && c != '\\' {
			i++
			continue
		}
		b = append(b, s[start:i]...)
		switch c {
		case '"':
			b = append(b, `\"`...)
		case '\\':
			b = append(b, `\\`...)
		case '\n':
			b = append(b, `\n`...)
		case '\r':
			b = append(b, `\r`...)
		case '\t':
			b = append(b, `\t`...)
		default:
			b = append(b, `\u00`...)
			b = append(b, "0123456789abcdef"[c>>4], "0123456789abcdef"[c&15])
		}
		i++
		start = i
	}
	b = append(b, s[start:]...)
	return append(b, '"')
}

// ----- reading -----

// jsonMaxDepth: the most objects and arrays inside one another (System.Text.Json's MaxDepth of the JSON-LD reader).
const jsonMaxDepth = 64

// jsonError is a place in the text where it stops being JSON.
type jsonError struct {
	message string
	offset  int
}

func (e *jsonError) Error() string { return e.message }

// jsonReader reads JSON as System.Text.Json's Utf8JsonReader does with the options of the .NET JSON-LD reader:
// comments skipped (anywhere but between a property name and its ':'), trailing commas allowed, at most 64 levels, several values one after another (with or without
// white space between them), and nothing else: no NaN or Infinity, no single quotes, no escapes JSON does not have,
// no raw control chars in strings, no leading zeros, a number ended only by white space, ',', ']', '}' or '/'.
type jsonReader struct {
	s   string
	pos int
	err *jsonError
}

// readJSONValues reads the values of the text one after another; on an error, those read before it and the error.
func readJSONValues(text string, values []JSONValue) ([]JSONValue, *jsonError) {
	r := jsonReader{s: text}
	for {
		if !r.skip() {
			return values, r.err
		}
		if r.pos >= len(r.s) {
			return values, nil
		}
		var v JSONValue
		if !r.value(&v, 0) {
			return values, r.err
		}
		values = append(values, v)
	}
}

func (r *jsonReader) fail(message string) bool {
	if r.err == nil {
		r.err = &jsonError{message: message, offset: r.pos}
	}
	return false
}

// skip passes white space and comments; false on a broken comment.
func (r *jsonReader) skip() bool {
	s := r.s
	for r.pos < len(s) {
		switch s[r.pos] {
		case ' ', '\t', '\n', '\r':
			r.pos++
		case '/':
			if r.pos+1 >= len(s) {
				return r.fail("unexpected end of data in a comment")
			}
			switch s[r.pos+1] {
			case '/':
				i := r.pos + 2
				for i < len(s) && s[i] != '\n' && s[i] != '\r' {
					// U+2028 and U+2029 end no comment, and System.Text.Json refuses them there
					if s[i] == 0xE2 && i+2 < len(s) && s[i+1] == 0x80 && (s[i+2] == 0xA8 || s[i+2] == 0xA9) {
						r.pos = i
						return r.fail("a line or paragraph separator in a comment")
					}
					i++
				}
				r.pos = i
			case '*':
				end := strings.Index(s[r.pos+2:], "*/")
				if end < 0 {
					r.pos = len(s)
					return r.fail("a comment that is not closed")
				}
				r.pos += 2 + end + 2
			default:
				r.pos++
				return r.fail("'/' that starts no comment")
			}
		default:
			return true
		}
	}
	return true
}

// value reads one value at r.pos (white space already passed); depth is the number of open objects and arrays.
func (r *jsonReader) value(v *JSONValue, depth int) bool {
	s := r.s
	if r.pos >= len(s) {
		return r.fail("unexpected end of data")
	}
	switch c := s[r.pos]; {
	case c == '{':
		return r.object(v, depth)
	case c == '[':
		return r.array(v, depth)
	case c == '"':
		v.Kind = JSONString
		return r.str(&v.Text)
	case c == '-' || c >= '0' && c <= '9':
		v.Kind = JSONNumber
		return r.number(&v.Text)
	case c == 't':
		v.Kind = JSONTrue
		return r.literal("true")
	case c == 'f':
		v.Kind = JSONFalse
		return r.literal("false")
	case c == 'n':
		v.Kind = JSONNull
		return r.literal("null")
	}
	return r.fail("not the start of a value")
}

func (r *jsonReader) literal(word string) bool {
	if !strings.HasPrefix(r.s[r.pos:], word) {
		return r.fail("not a literal")
	}
	r.pos += len(word)
	return true
}

func (r *jsonReader) object(v *JSONValue, depth int) bool {
	if depth >= jsonMaxDepth {
		return r.fail("the depth is more than 64")
	}
	v.Kind = JSONObject
	r.pos++ // '{'
	if !r.skip() {
		return false
	}
	if r.pos < len(r.s) && r.s[r.pos] == '}' {
		r.pos++
		v.Members = []JSONMember{}
		return true
	}
	var members []JSONMember
	for {
		// a property name, ':' and a value
		if r.pos >= len(r.s) || r.s[r.pos] != '"' {
			return r.fail("a property name was expected")
		}
		members = append(members, JSONMember{})
		m := &members[len(members)-1]
		if !r.str(&m.Name) {
			return false
		}
		// white space before the ':', but no comment: System.Text.Json refuses one there
		for r.pos < len(r.s) && (r.s[r.pos] == ' ' || r.s[r.pos] == '\t' || r.s[r.pos] == '\n' || r.s[r.pos] == '\r') {
			r.pos++
		}
		if r.pos >= len(r.s) || r.s[r.pos] != ':' {
			return r.fail("':' was expected after a property name")
		}
		r.pos++
		if !r.skip() || !r.value(&m.Value, depth+1) || !r.skip() {
			return false
		}
		if r.pos >= len(r.s) {
			return r.fail("unexpected end of data in an object")
		}
		switch r.s[r.pos] {
		case '}':
			r.pos++
			v.Members = members
			return true
		case ',':
			r.pos++
			if !r.skip() {
				return false
			}
			if r.pos < len(r.s) && r.s[r.pos] == '}' { // a trailing comma
				r.pos++
				v.Members = members
				return true
			}
		default:
			return r.fail("',' or '}' was expected")
		}
	}
}

func (r *jsonReader) array(v *JSONValue, depth int) bool {
	if depth >= jsonMaxDepth {
		return r.fail("the depth is more than 64")
	}
	v.Kind = JSONArray
	r.pos++ // '['
	if !r.skip() {
		return false
	}
	if r.pos < len(r.s) && r.s[r.pos] == ']' {
		r.pos++
		v.Items = []JSONValue{}
		return true
	}
	var items []JSONValue
	for {
		items = append(items, JSONValue{})
		if !r.value(&items[len(items)-1], depth+1) || !r.skip() {
			return false
		}
		if r.pos >= len(r.s) {
			return r.fail("unexpected end of data in an array")
		}
		switch r.s[r.pos] {
		case ']':
			r.pos++
			v.Items = items
			return true
		case ',':
			r.pos++
			if !r.skip() {
				return false
			}
			if r.pos < len(r.s) && r.s[r.pos] == ']' { // a trailing comma
				r.pos++
				v.Items = items
				return true
			}
		default:
			return r.fail("',' or ']' was expected")
		}
	}
}

// number reads a number as JSON writes it, which must be followed by the end, white space, ',', ']', '}' or '/'.
func (r *jsonReader) number(text *string) bool {
	s, i := r.s, r.pos
	digits := func() int {
		start := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		return i - start
	}
	if s[i] == '-' {
		i++
	}
	switch {
	case i < len(s) && s[i] == '0':
		i++
	case i < len(s) && s[i] >= '1' && s[i] <= '9':
		digits()
	default:
		r.pos = i
		return r.fail("a digit was expected")
	}
	if i < len(s) && s[i] == '.' {
		i++
		if digits() == 0 {
			r.pos = i
			return r.fail("a digit was expected after '.'")
		}
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		if digits() == 0 {
			r.pos = i
			return r.fail("a digit was expected in the exponent")
		}
	}
	if i < len(s) {
		switch s[i] {
		case ' ', '\t', '\n', '\r', ',', ']', '}', '/':
		default:
			r.pos = i
			return r.fail("a number must be followed by a delimiter")
		}
	}
	*text = s[r.pos:i]
	r.pos = i
	return true
}

// str reads a string at r.pos ('"'): the text without escapes is a part of the source; escapes are decoded, a lone
// surrogate as U+FFFD.
func (r *jsonReader) str(text *string) bool {
	s := r.s
	start := r.pos + 1
	i := start
	for i < len(s) {
		c := s[i]
		if c == '"' {
			*text = s[start:i]
			r.pos = i + 1
			return true
		}
		if c == '\\' {
			break
		}
		if c < 0x20 {
			r.pos = i
			return r.fail("a control char in a string")
		}
		i++
	}
	if i >= len(s) {
		r.pos = i
		return r.fail("a string that is not closed")
	}

	// with escapes
	b := make([]byte, 0, i-start+16)
	b = append(b, s[start:i]...)
	for i < len(s) {
		c := s[i]
		switch {
		case c == '"':
			*text = string(b)
			r.pos = i + 1
			return true
		case c < 0x20:
			r.pos = i
			return r.fail("a control char in a string")
		case c != '\\':
			b = append(b, c)
			i++
			continue
		}
		if i+1 >= len(s) {
			r.pos = i
			return r.fail("a string that is not closed")
		}
		switch s[i+1] {
		case '"', '\\', '/':
			b = append(b, s[i+1])
		case 'b':
			b = append(b, '\b')
		case 'f':
			b = append(b, '\f')
		case 'n':
			b = append(b, '\n')
		case 'r':
			b = append(b, '\r')
		case 't':
			b = append(b, '\t')
		case 'u':
			u, ok := hex4(s, i+2)
			if !ok {
				r.pos = i
				return r.fail("\\u without four hex digits")
			}
			i += 6
			if u >= 0xD800 && u < 0xDC00 && i+1 < len(s) && s[i] == '\\' && s[i+1] == 'u' {
				if low, ok := hex4(s, i+2); ok && low >= 0xDC00 && low < 0xE000 {
					b = utf8.AppendRune(b, 0x10000+(u-0xD800)<<10+(low-0xDC00))
					i += 6
					continue
				}
			}
			b = utf8.AppendRune(b, u) // a lone surrogate is written as U+FFFD
			continue
		default:
			r.pos = i
			return r.fail("an escape JSON does not have")
		}
		i += 2
	}
	r.pos = i
	return r.fail("a string that is not closed")
}

func hex4(s string, i int) (rune, bool) {
	if i+4 > len(s) {
		return 0, false
	}
	var u rune
	for _, c := range []byte(s[i : i+4]) {
		switch {
		case c >= '0' && c <= '9':
			u = u<<4 | rune(c-'0')
		case c >= 'a' && c <= 'f':
			u = u<<4 | rune(c-'a'+10)
		case c >= 'A' && c <= 'F':
			u = u<<4 | rune(c-'A'+10)
		default:
			return 0, false
		}
	}
	return u, true
}
