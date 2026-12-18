package fasthtmlparser

import (
	"net/url"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// StructuredDataSource is where an item of structured data was written.
type StructuredDataSource int

// The sources of structured data. Only JSON-LD is read so far; microdata and Open Graph will come as calls of their
// own, giving items of the same form.
const (
	SourceJSONLD    StructuredDataSource = iota // a <script type="application/ld+json"> block
	SourceMicrodata                             // itemscope, itemtype and itemprop attributes; not read yet
	SourceOpenGraph                             // <meta property="og:..."> tags; not read yet
)

// String returns the name of the source as the .NET version writes it ("JsonLd", "Microdata", "OpenGraph").
func (s StructuredDataSource) String() string {
	switch s {
	case SourceJSONLD:
		return "JsonLd"
	case SourceMicrodata:
		return "Microdata"
	case SourceOpenGraph:
		return "OpenGraph"
	}
	return strconv.Itoa(int(s))
}

// StructuredDataError is a block of structured data that could not be read, even after the usual mistakes of sites
// were put right.
type StructuredDataError struct {
	Source   StructuredDataSource
	Position int    // where the block starts in the page: the byte offset of "<script"
	Message  string // what is wrong, as the JSON reader of this port says it
}

func (e StructuredDataError) String() string {
	return e.Source.String() + " at " + strconv.Itoa(e.Position) + ": " + e.Message
}

// StructuredData is the structured data of a page (schema.org and the like): the items it describes, such as a
// product with its offers, a breadcrumb list, an article or an organization, as Document.JSONLD read them.
//
// Items are the items at the top of the blocks: an array and a "@graph" are opened, so a page with
// {"@graph":[{"@type":"WebPage"},{"@type":"Product"}]} gives two items. The items inside them (the offers of a
// product, its brand) are read with StructuredItem.GetItems or found anywhere with FindAll.
//
// A block that is not JSON even after the usual mistakes are put right (raw line breaks and \' in strings, trailing
// commas and semicolons, comments, CDATA, several objects one after another) is left out and named in Errors.
//
// It is safe for concurrent use.
type StructuredData struct {
	Items  []*StructuredItem     // the items at the top of the blocks, in the order of the page
	Errors []StructuredDataError // the blocks that could not be read

	base    *url.URL
	idsOnce sync.Once
	ids     map[string]*StructuredItem
}

// emptyStructuredData is what a nil document gives.
var emptyStructuredData = &StructuredData{}

// structuredMaxDepth: how deep Find, FindAll and FindByID look into the items.
const structuredMaxDepth = 64

// FindAll returns every item of the type, at the top or inside another one (a Product in the mainEntity of a
// WebPage, the Offer items of a product), in the order of the page. The type is compared without the schema.org
// prefix and the case: "product" finds "https://schema.org/Product", but not "ProductGroup".
func (d *StructuredData) FindAll(typ string) []*StructuredItem {
	if d == nil {
		return nil
	}
	typ = shortType(typ)
	var found []*StructuredItem
	for _, item := range d.Items {
		d.walk(item.Value, item, 0, &found, typ)
	}
	return found
}

// Find returns the first item of the type, at the top or inside another one; nil when there is none. See FindAll.
func (d *StructuredData) Find(typ string) *StructuredItem {
	if d == nil {
		return nil
	}
	typ = shortType(typ)
	var found []*StructuredItem
	for _, item := range d.Items {
		if d.walk(item.Value, item, 0, &found, typ) {
			break
		}
	}
	if len(found) == 0 {
		return nil
	}
	return found[0]
}

// FindByID returns the item with this "@id", at the top or inside another one, as it is written (no address is made
// absolute). A reference (an object with only "@id") does not count. Nil when there is none.
func (d *StructuredData) FindByID(id string) *StructuredItem {
	if d == nil {
		return nil
	}
	d.idsOnce.Do(func() {
		ids := map[string]*StructuredItem{}
		for _, item := range d.Items {
			d.index(item.Value, item, 0, ids)
		}
		d.ids = ids
	})
	return d.ids[id]
}

// walk adds the items of the type in v to found; true once one is found and found already had one (Find stops).
func (d *StructuredData) walk(v *JSONValue, top *StructuredItem, depth int, found *[]*StructuredItem, typ string) bool {
	if depth > structuredMaxDepth {
		return false
	}
	switch v.Kind {
	case JSONArray:
		for i := range v.Items {
			d.walk(&v.Items[i], top, depth+1, found, typ)
		}
		return false
	case JSONObject:
	default:
		return false
	}
	if hasType(v, typ) {
		if depth == 0 {
			*found = append(*found, top)
		} else {
			*found = append(*found, top.nested(v))
		}
	}
	for i := range v.Members {
		if skippedProperty(v.Members[i].Name) {
			continue
		}
		d.walk(&v.Members[i].Value, top, depth+1, found, typ)
	}
	return false
}

func (d *StructuredData) index(v *JSONValue, top *StructuredItem, depth int, ids map[string]*StructuredItem) {
	if depth > structuredMaxDepth {
		return
	}
	switch v.Kind {
	case JSONArray:
		for i := range v.Items {
			d.index(&v.Items[i], top, depth+1, ids)
		}
		return
	case JSONObject:
	default:
		return
	}
	if id := idOf(v); id != "" && !isReference(v) {
		if _, ok := ids[id]; !ok {
			if depth == 0 {
				ids[id] = top
			} else {
				ids[id] = top.nested(v)
			}
		}
	}
	for i := range v.Members {
		if skippedProperty(v.Members[i].Name) {
			continue
		}
		d.index(&v.Members[i].Value, top, depth+1, ids)
	}
}

// skippedProperty: "@graph" was opened into items of its own; "@context" holds no items.
func skippedProperty(name string) bool { return name == "@context" || name == "@graph" }

// StructuredItem is one item of the structured data of a page: a product, an offer, a breadcrumb list, an article,
// a person… with its properties as the page wrote them.
//
// Value is the item in the form of JSON-LD, whatever the source: an object with "@type", maybe "@id", and its
// properties, where an item inside it is an object and a property given more than once is an array.
//
// Sites write the same thing in different ways: a price as 1990 or "1990", one image as a string and several as an
// array, a brand as "Apple" or {"@type":"Brand","name":"Apple"}. The Get methods take each of these: a number and a
// string give the same GetString and GetDecimal, an array gives its first value, and GetItems follows an
// {"@id":...} reference to the item with that id. Read through them rather than through Value.
type StructuredItem struct {
	// Types are the types ("@type") without the schema.org prefix: "https://schema.org/Product" gives "Product".
	// Empty when the item has none. A type of another vocabulary is kept whole.
	Types []string
	// ID is the "@id" as it is written (often an address or "#product"); "" when there is none.
	ID string
	// Source is where the item was written.
	Source StructuredDataSource
	// Position is where its block starts in the page: the byte offset of "<script". An item inside another one has
	// the position of that one.
	Position int
	// Value is the item as a JSON object, in the form of JSON-LD.
	Value *JSONValue

	owner *StructuredData
}

func (d *StructuredData) newItem(v *JSONValue, source StructuredDataSource, position int) *StructuredItem {
	return &StructuredItem{Types: typesOf(v), ID: idOf(v), Source: source, Position: position, Value: v, owner: d}
}

func (it *StructuredItem) nested(v *JSONValue) *StructuredItem {
	return it.owner.newItem(v, it.Source, it.Position)
}

// Is reports whether the item is of the type, compared without the schema.org prefix and the case. Only the type
// itself: a NewsArticle is not an Article here.
func (it *StructuredItem) Is(typ string) bool {
	if it == nil {
		return false
	}
	typ = shortType(typ)
	for _, t := range it.Types {
		if ordinalEqualFold(t, typ) {
			return true
		}
	}
	return false
}

// Has reports whether the item has the property, whatever its value.
func (it *StructuredItem) Has(property string) bool { return it.get(property) != nil }

// GetString returns the value of the property as text: a string trimmed and with HTML entities decoded (sites put
// &amp; and &nbsp; into JSON), a number as it is written, true or false; the first one of an array; the "@value"
// of a value object. "" when the property is missing, empty or an item.
func (it *StructuredItem) GetString(property string) string {
	if v := it.get(property); v != nil {
		s, _ := jsonLDText(v)
		return s
	}
	return ""
}

// GetStrings returns every value of the property as text (see GetString): one for a single value, those of an
// array, none when missing.
func (it *StructuredItem) GetStrings(property string) []string {
	v := it.get(property)
	if v == nil {
		return []string{}
	}
	if v.Kind != JSONArray {
		if s, ok := jsonLDText(v); ok {
			return []string{s}
		}
		return []string{}
	}
	list := []string{}
	for i := range v.Items {
		if s, ok := jsonLDText(&v.Items[i]); ok {
			list = append(list, s)
		}
	}
	return list
}

// GetDecimal returns the value of the property as a decimal number, written as the .NET version writes its decimal
// ("1990.50": digits, '.' and a '-' sign; never an exponent): a JSON number, or a string such as "1990", "1 990,50" or
// "1,990.50" (spaces and the thousands separator are dropped). The first one of an array. false when the property
// is missing or is not a number (or does not fit a .NET decimal: about ±7.9e28, 28 places after the point).
func (it *StructuredItem) GetDecimal(property string) (string, bool) {
	if v := it.get(property); v != nil {
		return jsonLDNumber(v)
	}
	return "", false
}

// GetFloat is GetDecimal as a float64.
func (it *StructuredItem) GetFloat(property string) (float64, bool) {
	s, ok := it.GetDecimal(property)
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil
}

// GetURL returns the value of the property as an address, made absolute against the address of the page when it
// has one: a string, or the "url", "contentUrl" or "@id" of an item (an ImageObject). The first one of an array. ""
// when missing.
func (it *StructuredItem) GetURL(property string) string {
	if v := it.get(property); v != nil {
		if u, ok := it.url(v); ok {
			return it.resolve(u)
		}
	}
	return ""
}

// GetURLs returns every address of the property (see GetURL), such as all the images of a product.
func (it *StructuredItem) GetURLs(property string) []string {
	v := it.get(property)
	if v == nil {
		return []string{}
	}
	if v.Kind != JSONArray {
		if u, ok := it.url(v); ok {
			return []string{it.resolve(u)}
		}
		return []string{}
	}
	list := []string{}
	for i := range v.Items {
		if u, ok := it.url(&v.Items[i]); ok {
			list = append(list, it.resolve(u))
		}
	}
	return list
}

// GetItem returns the first item of the property (see GetItems); nil when there is none.
func (it *StructuredItem) GetItem(property string) *StructuredItem {
	v := it.get(property)
	if v == nil {
		return nil
	}
	switch v.Kind {
	case JSONObject:
		return it.item(v)
	case JSONArray:
		for i := range v.Items {
			if v.Items[i].Kind == JSONObject {
				return it.item(&v.Items[i])
			}
		}
	}
	return nil
}

// GetItems returns the items of the property: one for an object, those of an array. A reference ({"@id":"#offer"})
// gives the item with that id on the page when there is one. Strings and numbers are not items: read them with
// GetString.
func (it *StructuredItem) GetItems(property string) []*StructuredItem {
	v := it.get(property)
	if v == nil {
		return []*StructuredItem{}
	}
	switch v.Kind {
	case JSONObject:
		return []*StructuredItem{it.item(v)}
	case JSONArray:
		list := []*StructuredItem{}
		for i := range v.Items {
			if v.Items[i].Kind == JSONObject {
				list = append(list, it.item(&v.Items[i]))
			}
		}
		return list
	}
	return []*StructuredItem{}
}

// String returns the types and the id, for debugging.
func (it *StructuredItem) String() string {
	if it == nil {
		return ""
	}
	s := "(no type)"
	if len(it.Types) > 0 {
		s = strings.Join(it.Types, ", ")
	}
	if it.ID != "" {
		s += " " + it.ID
	}
	return s
}

func (it *StructuredItem) item(v *JSONValue) *StructuredItem {
	if isReference(v) {
		if id := idOf(v); id != "" {
			if target := it.owner.FindByID(id); target != nil {
				return target
			}
		}
	}
	return it.nested(v)
}

func (it *StructuredItem) get(property string) *JSONValue {
	if it == nil {
		return nil
	}
	return it.Value.Get(property)
}

// ----- values -----

// jsonLDText: the value as text (see GetString); false for none.
func jsonLDText(v *JSONValue) (string, bool) {
	switch v.Kind {
	case JSONString:
		text := v.Text
		if text == "" {
			return "", false
		}
		if strings.IndexByte(text, '&') >= 0 {
			text = decodeHTML(text, false)
		}
		text = mdTrimSpace(text)
		return text, text != ""
	case JSONNumber:
		return v.Text, true
	case JSONTrue:
		return "true", true
	case JSONFalse:
		return "false", true
	case JSONArray:
		for i := range v.Items {
			if s, ok := jsonLDText(&v.Items[i]); ok {
				return s, true
			}
		}
	case JSONObject:
		if inner := v.Get("@value"); inner != nil && inner.Kind != JSONObject {
			return jsonLDText(inner)
		}
	}
	return "", false
}

func jsonLDNumber(v *JSONValue) (string, bool) {
	switch v.Kind {
	case JSONNumber:
		return parseDecimal(v.Text, true)
	case JSONString:
		text, _ := jsonLDText(v)
		return parseLooseNumber(text)
	case JSONArray:
		for i := range v.Items {
			if s, ok := jsonLDNumber(&v.Items[i]); ok {
				return s, true
			}
		}
	case JSONObject:
		if inner := v.Get("@value"); inner != nil && inner.Kind != JSONObject {
			return jsonLDNumber(inner)
		}
	}
	return "", false
}

// parseLooseNumber reads "1990", "1 990,50", "1,990.50", "1.990,50", "-5": the separator that comes last is the
// decimal one.
func parseLooseNumber(text string) (string, bool) {
	if text == "" {
		return "", false
	}
	buffer := make([]byte, 0, len(text))
	dots, commas, lastDot, lastComma := 0, 0, -1, -1
	for _, c := range text {
		if unicode.IsSpace(c) || c == '\'' || c == '’' { // 1 990, 1'990, U+00A0, U+202F
			continue
		}
		switch {
		case c == '.':
			dots++
			lastDot = len(buffer)
		case c == ',':
			commas++
			lastComma = len(buffer)
		case c >= '0' && c <= '9':
		case len(buffer) == 0 && (c == '-' || c == '+'):
		default:
			return "", false
		}
		buffer = append(buffer, byte(c))
	}

	// the decimal separator, or -1 when there is none
	point := -1
	switch {
	case dots > 0 && commas > 0:
		point = max(lastDot, lastComma)
	case commas == 1:
		if len(buffer)-lastComma-1 != 3 { // "1,990" is a thousand
			point = lastComma
		}
	case dots == 1:
		point = lastDot
	}

	written := 0
	for i, c := range buffer {
		if c == '.' || c == ',' {
			if i != point {
				continue
			}
			c = '.'
		}
		buffer[written] = c
		written++
	}
	return parseDecimal(string(buffer[:written]), false)
}

// url: the address of a value before it is resolved (see GetURL).
func (it *StructuredItem) url(v *JSONValue) (string, bool) {
	switch v.Kind {
	case JSONString:
		return jsonLDText(v)
	case JSONObject:
		return it.objectURL(v)
	case JSONArray:
		for i := range v.Items {
			item := &v.Items[i]
			switch item.Kind {
			case JSONString:
				if s, ok := jsonLDText(item); ok {
					return s, true
				}
			case JSONObject:
				if s, ok := it.objectURL(item); ok {
					return s, true
				}
			}
		}
	}
	return "", false
}

func (it *StructuredItem) objectURL(v *JSONValue) (string, bool) {
	// {"@id":"#primaryimage"}: the address of the ImageObject with that id, not the id itself
	if isReference(v) {
		if id := idOf(v); id != "" {
			if target := it.owner.FindByID(id); target != nil {
				v = target.Value
			}
		}
	}
	for _, name := range [...]string{"url", "contentUrl", "@id"} {
		if inner := v.Get(name); inner != nil {
			if s, ok := jsonLDText(inner); ok {
				return s, true
			}
		}
	}
	return "", false
}

// resolve makes an address absolute against the page as Uri.TryCreate(pageUri, url) does on Windows (where the
// .NET data is made); the address as it is without a page address or when System.Uri does not take it. Found by
// comparing with .NET 10 on random addresses: an address with a scheme is kept as it is written, whether System.Uri
// reads it or not ("https://e xample.com"), except one with the scheme of the page and no "//" ("https:/a",
// "https:a"), which is relative to the page; "c:\x" and "\\host\x" are files, "c:x" is kept; a backslash is a '/'
// of the path, but "\/host" is a host; "//host" with a char no host has is kept as it is.
func (it *StructuredItem) resolve(link string) string {
	if it.owner.base == nil {
		return link
	}
	return resolveAsDotNet(link, it.owner.base)
}

// resolveAsDotNet is Uri.TryCreate(pageUri, link) as StructuredItem.resolve describes it, for a page with an
// address: an absolute address (not a file) as it is, otherwise the address made from the page's.
func resolveAsDotNet(link string, base *url.URL) string {
	if link == "" {
		return displayString(base) // the page itself, with its #fragment
	}
	original := link
	if colon := schemeEnd(link); colon > 0 {
		rest := link[colon+1:]
		authority := len(rest) >= 2 && (rest[0] == '/' || rest[0] == '\\') && (rest[1] == '/' || rest[1] == '\\')
		if mdEqualFold(link[:colon], "file") && authority {
			return "file:" + rest // written anew by Uri.ToString: the scheme in lower case
		}
		if !mdEqualFold(link[:colon], strings.ToLower(base.Scheme)) || authority {
			return link
		}
		switch {
		case rest == "":
			return displayString(base)
		case rest[0] != '/' && rest[0] != '\\':
			rest = "./" + rest // as it is, white space too; "?q" in the directory of the page, not on the page
		}
		link = rest
	} else if len(link) >= 3 && isASCIILetter(link[0]) && link[1] == ':' {
		if link[2] == '/' || link[2] == '\\' {
			return "file:///" + unescapeForDisplay(windowsPath.Replace(link))
		}
		return link
	}

	switch {
	case strings.HasPrefix(link, `\\`):
		return "file://" + unescapeForDisplay(windowsPath.Replace(link[2:]))
	case strings.HasPrefix(link, "//") || strings.HasPrefix(link, `\/`):
		if !validAuthority(link[2:]) {
			return original
		}
		link = "//" + link[2:]
	case strings.HasPrefix(link, `\`) || strings.HasPrefix(link, `/\`):
		// "\x" is "/x" and "/\x" the path "//x" ("/./" keeps net/url from reading a host there)
		if len(link) > 1 && link[1] == '\\' {
			link = "/.//" + link[2:]
		} else {
			link = "/" + link[1:]
		}
	}
	if resolved, ok := resolveLink(link, base); ok {
		return resolved
	}
	return original
}

// windowsPath: a Windows path in a file URL: '/' for '\', '?' and '#' escaped.
var windowsPath = strings.NewReplacer(`\`, "/", "?", "%3F", "#", "%23")

// validAuthority: whether System.Uri takes the host of "//host:port/..." (the text after "//"): letters, digits,
// '-', '_', '.' and chars outside ASCII, no empty label but the last, or an IPv6 address in brackets; a port of
// digits up to 65535.
func validAuthority(s string) bool {
	if end := strings.IndexAny(s, "/?#\\"); end >= 0 {
		s = s[:end]
	}
	if at := strings.LastIndexByte(s, '@'); at >= 0 {
		s = s[at+1:]
	}
	if strings.HasPrefix(s, "[") {
		end := strings.IndexByte(s, ']')
		if end < 0 {
			return false
		}
		s = s[end+1:]
		return s == "" || s[0] == ':' && isDigits(s[1:])
	}
	if colon := strings.IndexByte(s, ':'); colon >= 0 {
		if port := s[colon+1:]; !isDigits(port) || len(port) > 5 || len(port) == 5 && port > "65535" {
			return false
		}
		s = s[:colon]
	}
	// no empty label but a last one ("a.com.")
	if s == "" || s[0] == '.' || strings.Contains(s, "..") {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x80 && !isASCIILetter(c) && (c < '0' || c > '9') && c != '-' && c != '_' && c != '.' {
			return false
		}
	}
	return true
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// schemeEnd: the index of the ':' after a scheme as System.Uri reads one (a letter, then letters, digits, '+', '-'
// or '.'; at least two chars: "c:" is a drive); 0 when the address has none.
func schemeEnd(link string) int {
	for i := 0; i < len(link); i++ {
		c := link[i]
		switch {
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
		case i > 0 && (c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.'):
		case c == ':' && i >= 2:
			return i
		default:
			return 0
		}
	}
	return 0
}

// ----- types and ids -----

var schemaPrefixes = [...]string{"https://schema.org/", "http://schema.org/", "https://www.schema.org/", "http://www.schema.org/", "schema:"}

// shortType: the type trimmed and without a schema.org prefix.
func shortType(t string) string {
	t = mdTrimSpace(t)
	for _, prefix := range schemaPrefixes {
		if mdHasPrefixFold(t, prefix) {
			return t[len(prefix):]
		}
	}
	return t
}

func typesOf(v *JSONValue) []string {
	t := v.Get("@type")
	if t == nil {
		return []string{}
	}
	switch t.Kind {
	case JSONString:
		if t.Text != "" {
			if short := shortType(t.Text); short != "" {
				return []string{short}
			}
		}
	case JSONArray:
		list := []string{}
		for i := range t.Items {
			if item := &t.Items[i]; item.Kind == JSONString && item.Text != "" {
				if short := shortType(item.Text); short != "" {
					list = append(list, short)
				}
			}
		}
		return list
	}
	return []string{}
}

// hasType: whether the object has the type (given short); compared without the prefix and the case.
func hasType(v *JSONValue, typ string) bool {
	t := v.Get("@type")
	if t == nil {
		return false
	}
	switch t.Kind {
	case JSONString:
		return ordinalEqualFold(shortType(t.Text), typ)
	case JSONArray:
		for i := range t.Items {
			if item := &t.Items[i]; item.Kind == JSONString && ordinalEqualFold(shortType(item.Text), typ) {
				return true
			}
		}
	}
	return false
}

// idOf: the "@id" string trimmed; "" when there is none or it is blank.
func idOf(v *JSONValue) string {
	if id := v.Get("@id"); id != nil && id.Kind == JSONString {
		return mdTrimSpace(id.Text)
	}
	return ""
}

// isReference: an object that only points to an item: {"@id":"#product"}.
func isReference(v *JSONValue) bool {
	if v.Kind != JSONObject || len(v.Members) == 0 {
		return false
	}
	for i := range v.Members {
		if v.Members[i].Name != "@id" {
			return false
		}
	}
	return true
}

// ordinalEqualFold compares as .NET's StringComparison.OrdinalIgnoreCase: each char in upper case by the simple
// mapping, except that no char outside ASCII equals one inside it (ı and I, ſ and S, K and the Kelvin sign differ).
func ordinalEqualFold(a, b string) bool {
	for a != "" && b != "" {
		ra, na := utf8.DecodeRuneInString(a)
		rb, nb := utf8.DecodeRuneInString(b)
		a, b = a[na:], b[nb:]
		if ra == rb {
			continue
		}
		if ra < utf8.RuneSelf || rb < utf8.RuneSelf {
			if ra >= utf8.RuneSelf || rb >= utf8.RuneSelf {
				return false
			}
			if 'a' <= ra && ra <= 'z' {
				ra -= 'a' - 'A'
			}
			if 'a' <= rb && rb <= 'z' {
				rb -= 'a' - 'A'
			}
			if ra != rb {
				return false
			}
			continue
		}
		if unicode.ToUpper(ra) != unicode.ToUpper(rb) {
			return false
		}
	}
	return a == "" && b == ""
}
