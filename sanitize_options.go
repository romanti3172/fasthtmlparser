package fasthtmlparser

import (
	"sort"
	"strings"
	"sync"
)

// StringSet is a set of names that ignores ASCII case: tags, attributes, URL schemes, CSS properties.
// The names are kept in lower case.
type StringSet map[string]struct{}

// NewStringSet returns a set of the names.
func NewStringSet(names ...string) StringSet {
	s := make(StringSet, len(names))
	for _, name := range names {
		s.Add(name)
	}
	return s
}

// Add adds the names.
func (s StringSet) Add(names ...string) {
	for _, name := range names {
		s[strings.ToLower(name)] = struct{}{}
	}
}

// Remove removes the names.
func (s StringSet) Remove(names ...string) {
	for _, name := range names {
		delete(s, strings.ToLower(name))
	}
}

// Contains reports whether the name is in the set, ignoring ASCII case.
func (s StringSet) Contains(name string) bool {
	return setHas(s, name)
}

// Names returns the names of the set in lower case, sorted.
func (s StringSet) Names() []string {
	names := make([]string, 0, len(s))
	for name := range s {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// setHas looks a name up in a set of lower-case names without allocating.
func setHas(s map[string]struct{}, name string) bool {
	if len(s) == 0 {
		return false
	}
	if isLowerASCII(name) {
		_, ok := s[name]
		return ok
	}
	if len(name) <= 64 {
		var buf [64]byte
		for i := 0; i < len(name); i++ {
			c := name[i]
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			buf[i] = c
		}
		_, ok := s[string(buf[:len(name)])] // no allocation: a lookup with a converted []byte
		return ok
	}
	_, ok := s[asciiLower(name)]
	return ok
}

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// SanitizeOptions says what Sanitize keeps of untrusted HTML: the tags, attributes, URL schemes and CSS properties
// that are allowed. Make it with NewSanitizeOptions, which fills every set with the defaults, and change the sets
// in place; nil options mean the defaults.
//
// The result is written anew, never copied from the input: every kept tag is written by its lower-case name with
// its kept attributes in double quotes, every text is escaped, and every element that is opened is closed. So a
// browser reads the result as the sanitizer wrote it, whatever was in the input.
//
// Whatever is in the sets, these are never written: attributes whose name starts with "on" (event handlers),
// srcdoc, and the tags script, style, template, noscript, noembed, noframes, xmp, plaintext, base, meta, link,
// frame, frameset, svg and math: in a browser their content is not read as HTML, so escaping it does not make it safe.
//
//	options := fasthtmlparser.NewSanitizeOptions()
//	options.AllowedTags.Add("iframe") // video embeds
//	options.AllowedAttributes.Add("allowfullscreen")
//	options.AllowedAttributes.Remove("style")
//	safe := fasthtmlparser.SanitizeHTMLWith(comment, options)
type SanitizeOptions struct {
	// AllowedTags are the tags that are kept. A tag that is not in the set is left out, its content stays (unless
	// the tag is in RemovedWithContent). Default: the tags of text, lists, tables, links, images and the page
	// sections (p, b, a, img, table, article, ...); no forms, frames or media.
	AllowedTags StringSet

	// AllowedAttributes are kept on every allowed tag. Default: href, src, alt, title, class, id, style, the table
	// and list attributes, and the old presentation attributes (align, width, color, ...).
	AllowedAttributes StringSet

	// URLAttributes hold a URL: a value whose scheme is not in AllowedSchemes is left out with its attribute
	// (javascript:, data:, vbscript:). srcset is checked URL by URL.
	URLAttributes StringSet

	// AllowedSchemes are the URL schemes that are kept. Default: http, https, mailto, tel. A relative URL has none
	// and is kept.
	AllowedSchemes StringSet

	// AllowedCSSProperties are kept in a style attribute (when style is allowed): colors, fonts, text alignment,
	// margins, padding, borders, sizes. A value with url(, expression, a backslash, a comment or '<' is left out
	// with its property.
	AllowedCSSProperties StringSet

	// RemovedWithContent are the tags left out together with their content: script, style, forms controls with
	// their options, frames, objects, media players with their fallback text, title, svg, math. Removing a tag
	// from this set keeps its content as text; an allowed tag is kept whether it is here or not.
	RemovedWithContent StringSet

	// AllowDataAttributes keeps data-* attributes. Default: false.
	AllowDataAttributes bool

	// AllowDataImages keeps images inlined in the page: a data:image/... URL (png, gif, jpeg, webp, avif, bmp,
	// ico; not svg) in src of img. Default: false.
	AllowDataImages bool

	// AbsoluteURLs makes relative URLs absolute when the document has a page URL (ParseWithURL). Default: true.
	AbsoluteURLs bool

	// LinkRel, when set, is the rel of every kept link (a with href), in place of its own: "nofollow noopener"
	// for links in comments. Default: "" (the link's own rel, if allowed).
	LinkRel string
}

// NewSanitizeOptions returns the default options, with sets of their own to change.
func NewSanitizeOptions() *SanitizeOptions {
	return &SanitizeOptions{
		AllowedTags:          NewStringSet(defaultSanitizeTags...),
		AllowedAttributes:    NewStringSet(defaultSanitizeAttributes...),
		URLAttributes:        NewStringSet(defaultSanitizeURLAttributes...),
		AllowedSchemes:       NewStringSet(defaultSanitizeSchemes...),
		AllowedCSSProperties: NewStringSet(defaultSanitizeCSSProperties...),
		RemovedWithContent:   NewStringSet(defaultSanitizeRemovedWithContent...),
		AbsoluteURLs:         true,
	}
}

var defaultSanitizeTags = []string{
	"a", "abbr", "acronym", "address", "area", "article", "aside", "b", "bdi", "bdo", "big", "blockquote", "br",
	"caption", "center", "cite", "code", "col", "colgroup", "data", "dd", "del", "details", "dfn", "dir", "div",
	"dl", "dt", "em", "figcaption", "figure", "font", "footer", "h1", "h2", "h3", "h4", "h5", "h6", "header",
	"hgroup", "hr", "i", "img", "ins", "kbd", "li", "main", "map", "mark", "menu", "nav", "ol", "p", "picture",
	"pre", "q", "rp", "rt", "ruby", "s", "samp", "section", "small", "source", "span", "strike", "strong", "sub",
	"summary", "sup", "table", "tbody", "td", "tfoot", "th", "thead", "time", "tr", "tt", "u", "ul", "var", "wbr",
}

var defaultSanitizeAttributes = []string{
	"abbr", "align", "alt", "axis", "bgcolor", "border", "cellpadding", "cellspacing", "cite", "class", "clear",
	"color", "cols", "colspan", "compact", "coords", "datetime", "dir", "face", "headers", "height", "href",
	"hreflang", "hspace", "id", "lang", "nowrap", "open", "rel", "rev", "reversed", "rowspan", "rules", "scope",
	"shape", "size", "sizes", "span", "src", "srcset", "start", "style", "summary", "target", "title", "type",
	"usemap", "valign", "value", "vspace", "width",
}

var defaultSanitizeURLAttributes = []string{
	"action", "background", "cite", "data", "formaction", "href", "icon", "longdesc", "manifest", "ping",
	"poster", "profile", "src", "srcset", "usemap", "xlink:href",
}

var defaultSanitizeSchemes = []string{"http", "https", "mailto", "tel"}

var defaultSanitizeCSSProperties = []string{
	"background-color", "border", "border-bottom", "border-bottom-color", "border-bottom-style",
	"border-bottom-width", "border-collapse", "border-color", "border-left", "border-left-color",
	"border-left-style", "border-left-width", "border-radius", "border-right", "border-right-color",
	"border-right-style", "border-right-width", "border-spacing", "border-style", "border-top", "border-top-color",
	"border-top-style", "border-top-width", "border-width", "caption-side", "clear", "color", "direction",
	"display", "float", "font", "font-family", "font-size", "font-style", "font-variant", "font-weight", "height",
	"letter-spacing", "line-height", "list-style-position", "list-style-type", "margin", "margin-bottom",
	"margin-left", "margin-right", "margin-top", "max-height", "max-width", "min-height", "min-width", "padding",
	"padding-bottom", "padding-left", "padding-right", "padding-top", "table-layout", "text-align",
	"text-decoration", "text-indent", "text-transform", "unicode-bidi", "vertical-align", "white-space", "width",
	"word-break", "word-spacing", "word-wrap",
}

var defaultSanitizeRemovedWithContent = []string{
	"applet", "audio", "button", "canvas", "datalist", "embed", "frame", "frameset", "iframe", "math",
	"noembed", "noframes", "noscript", "object", "plaintext", "script", "select", "style", "svg", "template",
	"textarea", "title", "video", "xmp",
}

// sanitizePolicy is SanitizeOptions read once per call: the known tags as flags by Tag, the sets in lower case.
// Made anew for each call with options, so a change of the options is seen by the next one.
type sanitizePolicy struct {
	allowed, removed [tagCount]bool
	allowedTags      map[string]struct{}
	removedTags      map[string]struct{}
	attributes       map[string]struct{}
	urlAttributes    map[string]struct{}
	schemes          map[string]struct{}
	cssProperties    map[string]struct{}
	dataAttributes   bool
	dataImages       bool
	absoluteURLs     bool
	linkRel          string // "" when the links keep their own rel
	lazyImages       bool   // the article extractor: lazy images get their real address (sanitizer.lazySource)
}

// Never written, whatever the options say: a browser does not read their content as HTML (raw text, foreign
// content, a template), or they change how the rest of the page is read (base, meta, link).
var sanitizeForbidden = []Tag{
	TagScript, TagStyle, TagTemplate, TagNoscript, TagNoembed, TagNoframes,
	TagXmp, TagPlaintext, TagBase, TagMeta, TagLink, TagFrame, TagFrameset,
	TagSvg, TagMath, TagComment, TagDoctype, TagXmlDeclaration, TagListing,
}

func newSanitizePolicy(o *SanitizeOptions) *sanitizePolicy {
	p := &sanitizePolicy{
		allowedTags:    lowerSet(o.AllowedTags),
		removedTags:    lowerSet(o.RemovedWithContent),
		attributes:     lowerSet(o.AllowedAttributes),
		urlAttributes:  lowerSet(o.URLAttributes),
		schemes:        lowerSet(o.AllowedSchemes),
		cssProperties:  lowerSet(o.AllowedCSSProperties),
		dataAttributes: o.AllowDataAttributes,
		dataImages:     o.AllowDataImages,
		absoluteURLs:   o.AbsoluteURLs,
		linkRel:        strings.TrimSpace(o.LinkRel),
	}
	for name := range p.allowedTags {
		if tag, ok := lookupTag(name); ok {
			p.allowed[tag] = true
		}
	}
	for name := range p.removedTags {
		if tag, ok := lookupTag(name); ok {
			p.removed[tag] = true
		}
	}
	for _, tag := range sanitizeForbidden {
		p.allowed[tag] = false
	}
	return p
}

// lowerSet: the set itself when its names are lower case (a StringSet filled by Add), a lower-case copy otherwise.
func lowerSet(s StringSet) map[string]struct{} {
	for name := range s {
		if !isLowerASCII(name) {
			copied := make(map[string]struct{}, len(s))
			for name := range s {
				copied[asciiLower(name)] = struct{}{}
			}
			return copied
		}
	}
	return s
}

var defaultSanitizePolicy = sync.OnceValue(func() *sanitizePolicy { return newSanitizePolicy(NewSanitizeOptions()) })

func policyOf(o *SanitizeOptions) *sanitizePolicy {
	if o == nil {
		return defaultSanitizePolicy()
	}
	return newSanitizePolicy(o)
}

// allowsCustom: a custom tag (a name not in Tag) is kept when it is in the set and is a plain name.
func (p *sanitizePolicy) allowsCustom(name string) bool {
	if !setHas(p.allowedTags, name) || name == "" || !isASCIILetter(name[0]) {
		return false
	}
	for i := 0; i < len(name); i++ {
		if c := name[i]; !isASCIILetter(c) && !isDigit(rune(c)) && c != '-' {
			return false
		}
	}
	return true
}

func isASCIILetter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }
