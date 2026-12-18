package fasthtmlparser

import (
	"bytes"
	"net/url"
	"strings"
	"unicode/utf8"
)

// Href returns the link a browser follows: the href attribute decoded and made absolute against the page URL
// (see ParseWithURL). An empty or missing href gives the page URL, as in a browser.
func (n *Node) Href() string {
	if n == nil {
		return ""
	}
	return correctLink(n.attrRaw(AttrHref), n.doc.url, n.doc.base)
}

// HrefFrom is Href resolved against baseURL instead of the page URL.
func (n *Node) HrefFrom(baseURL string) string {
	if n == nil {
		return ""
	}
	return correctLink(n.attrRaw(AttrHref), baseURL, absoluteURL(baseURL))
}

// Src returns the src attribute decoded and made absolute against the page URL.
func (n *Node) Src() string {
	if n == nil {
		return ""
	}
	return correctLink(n.attrRaw(AttrSrc), n.doc.url, n.doc.base)
}

// SrcFrom is Src resolved against baseURL instead of the page URL.
func (n *Node) SrcFrom(baseURL string) string {
	if n == nil {
		return ""
	}
	return correctLink(n.attrRaw(AttrSrc), baseURL, absoluteURL(baseURL))
}

// HrefMailTo returns the address of a mailto: link (everything after the first ':'), or "" for other links.
func (n *Node) HrefMailTo() string { return n.hrefAfterScheme("mailto") }

// HrefTelephone returns the number of a tel: link (everything after the first ':'), or "" for other links.
func (n *Node) HrefTelephone() string { return n.hrefAfterScheme("tel") }

func (n *Node) hrefAfterScheme(scheme string) string {
	href := strings.TrimSpace(decodeHTML(n.attrRaw(AttrHref), true))
	if len(href) < len(scheme) || !strings.EqualFold(href[:len(scheme)], scheme) {
		return ""
	}
	if i := strings.IndexByte(href, ':'); i >= 0 {
		return href[i+1:]
	}
	return ""
}

// correctLink: the raw attribute value with its character references decoded and made absolute against
// the page. Percent-escapes are part of the URL and are kept. An empty link gives the page URL.
func correctLink(raw, pageURL string, base *url.URL) string {
	if raw == "" {
		return pageURL
	}
	link := decodeHTML(raw, true)
	if base == nil || isAbsoluteLink(link) {
		return link
	}
	if resolved, ok := resolveLink(link, base); ok {
		return resolved
	}
	return link
}

// resolveLink makes a relative link (decoded) absolute against base, written as System.Uri writes it;
// false when the link cannot be read as a URL.
func resolveLink(link string, base *url.URL) (string, bool) {
	escaped, controls := escapeRelativeLink(strings.TrimSpace(link))
	ref, err := url.Parse(escaped)
	if err != nil {
		return "", false
	}
	// The fragment is always the link's (RFC 3986 5.2.2): net/url keeps the page's for a link without a path
	// ("#", "") and drops an empty one; System.Uri writes "page#" for "#".
	u := base.ResolveReference(ref)
	u.Fragment, u.RawFragment = ref.Fragment, ref.RawFragment
	if ref.Scheme == "" && ref.Host == "" && ref.Opaque == "" && ref.EscapedPath() != "" {
		// the dot segments removed as RFC 3986 5.2.4 does, as System.Uri does: net/url also drops the empty
		// segments that follow "..", so "a/..//x" would lose its "//"
		p := ref.EscapedPath()
		if p[0] != '/' {
			dir := base.EscapedPath()
			if dir == "" && base.Host != "" {
				dir = "/"
			}
			p = dir[:strings.LastIndexByte(dir, '/')+1] + p
		}
		p = removeDotSegments(p)
		if unescaped, err := url.PathUnescape(p); err == nil {
			u.Path, u.RawPath = unescaped, p
		}
	}
	resolved := displayString(u)
	if ref.Fragment == "" && strings.HasSuffix(escaped, "#") {
		resolved += "#"
	}
	if controls {
		resolved = unescapeControls(resolved)
	}
	return resolved, true
}

// removeDotSegments is remove_dot_segments of RFC 3986 (5.2.4).
func removeDotSegments(in string) string {
	out := make([]byte, 0, len(in))
	for in != "" {
		switch {
		case strings.HasPrefix(in, "../"):
			in = in[3:]
		case strings.HasPrefix(in, "./"):
			in = in[2:]
		case strings.HasPrefix(in, "/./"):
			in = in[2:]
		case in == "/.":
			in = "/"
		case strings.HasPrefix(in, "/../"), in == "/..":
			in = "/" + in[min(4, len(in)):]
			if i := bytes.LastIndexByte(out, '/'); i >= 0 {
				out = out[:i]
			} else {
				out = out[:0]
			}
		case in == "." || in == "..":
			in = ""
		default:
			i := strings.IndexByte(in[1:], '/')
			if i < 0 {
				out = append(out, in...)
				in = ""
			} else {
				out = append(out, in[:i+1]...)
				in = in[i+1:]
			}
		}
	}
	return string(out)
}

// escapeRelativeLink prepares a relative link for url.Parse so that the resolved URL keeps the link as it is
// written, as System.Uri does: net/url escapes a whole path anew ("(" as "%28", "%2F" as "/") when the path has
// a char it does not take as is, and it refuses control chars, a lone '%' and a ':' in the first segment.
// So those chars are escaped here (displayString decodes them again), '%' without two hex digits becomes "%25",
// '\' in the path becomes '/', and a first segment with ':' gets "./" before it. The authority of "//host/..."
// is left alone. controls: control chars were escaped, to be decoded after the resolution (see unescapeControls).
func escapeRelativeLink(link string) (escaped string, controls bool) {
	start := 0
	if strings.HasPrefix(link, "//") {
		start = 2
		for start < len(link) && link[start] != '/' && link[start] != '?' && link[start] != '#' {
			start++
		}
	}

	out := make([]byte, 0, len(link)+16)
	if start == 0 && !strings.HasPrefix(link, "/") {
		// "java script:x" is a path, not a scheme
		first := link
		if end := strings.IndexAny(link, "/?#"); end >= 0 {
			first = link[:end]
		}
		if strings.IndexByte(first, ':') >= 0 {
			out = append(out, "./"...)
		}
	}
	out = append(out, link[:start]...)

	inPath := true
	for i := start; i < len(link); i++ {
		c := link[i]
		switch {
		case c == '?' || c == '#':
			inPath = false
			out = append(out, c)
		case c == '\\' && inPath:
			out = append(out, '/')
		case c == '%':
			if i+2 < len(link) && isHex(link[i+1]) && isHex(link[i+2]) {
				out = append(out, c)
			} else {
				out = append(out, "%25"...)
			}
		case c < 0x20 || c == 0x7F:
			// lower-case hex, decoded again by unescapeControls
			out = append(out, '%', "0123456789abcdef"[c>>4], "0123456789abcdef"[c&15])
			controls = true
		case c == ' ' || c == '"' || c == '<' || c == '>' || c == '\\' || c == '^' || c == '`' ||
			c == '{' || c == '|' || c == '}' || c >= 0x80:
			out = append(out, '%', "0123456789ABCDEF"[c>>4], "0123456789ABCDEF"[c&15])
		default:
			out = append(out, c)
		}
	}
	return string(out), controls
}

// unescapeControls decodes the escapes of control chars that escapeRelativeLink wrote (lower-case hex, so that
// "%0A" written in the link stays): System.Uri keeps such chars as they are.
func unescapeControls(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) && (s[i+1] == '0' || s[i+1] == '1' || s[i+1] == '7') && isLowerHex(s[i+2]) {
			v := unhex(s[i+1])<<4 | unhex(s[i+2])
			if v < 0x20 || v == 0x7F {
				b.WriteByte(v)
				i += 2
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func isLowerHex(c byte) bool { return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' }

// displayString writes a resolved URL as the .NET version does (System.Uri.ToString): the scheme and host in lower
// case, no default port, an empty path as "/", and percent-escapes decoded except those of the characters that
// delimit URL parts ("%2F" stays) and of control characters; non-ASCII text is written as is.
func displayString(u *url.URL) string {
	var b strings.Builder
	b.WriteString(strings.ToLower(u.Scheme))
	b.WriteByte(':')
	if u.Opaque != "" {
		b.WriteString(u.Opaque)
	} else {
		if u.Host != "" || u.User != nil {
			b.WriteString("//")
			if u.User != nil {
				b.WriteString(u.User.String())
				b.WriteByte('@')
			}
			if host := strings.ToLower(u.Hostname()); strings.IndexByte(host, ':') >= 0 {
				b.WriteString("[" + host + "]") // IPv6
			} else {
				b.WriteString(host)
			}
			if port := u.Port(); port != "" && port != defaultPorts[strings.ToLower(u.Scheme)] {
				b.WriteByte(':')
				b.WriteString(port)
			}
		}
		path := u.EscapedPath()
		if path == "" && u.Host != "" {
			path = "/"
		}
		b.WriteString(unescapeForDisplay(path))
	}
	if u.RawQuery != "" || u.ForceQuery {
		b.WriteByte('?')
		b.WriteString(unescapeForDisplay(u.RawQuery))
	}
	if u.Fragment != "" {
		b.WriteByte('#')
		fragment := u.RawFragment // as written: a second '#' stays a '#', as in System.Uri
		if fragment == "" {
			fragment = u.EscapedFragment()
		}
		b.WriteString(unescapeForDisplay(fragment))
	}
	return b.String()
}

var defaultPorts = map[string]string{"http": "80", "https": "443", "ftp": "21", "ws": "80", "wss": "443"}

// unescapeForDisplay decodes %XX escapes except those of reserved and control characters;
// escaped bytes of non-ASCII text are decoded when they form valid UTF-8.
func unescapeForDisplay(s string) string {
	if strings.IndexByte(s, '%') < 0 {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '%' || i+2 >= len(s) || !isHex(s[i+1]) || !isHex(s[i+2]) {
			b.WriteByte(s[i])
			i++
			continue
		}
		c := unhex(s[i+1])<<4 | unhex(s[i+2])
		if c < 0x80 {
			if c < 0x20 || c == 0x7F || strings.IndexByte(`%/?#[]@:!$&'()*+,;=`, c) >= 0 {
				b.WriteString(s[i : i+3])
			} else {
				b.WriteByte(c)
			}
			i += 3
			continue
		}
		// a run of escaped bytes >= 0x80: decoded together when it is valid UTF-8
		j := i
		var run []byte
		for j+2 < len(s) && s[j] == '%' && isHex(s[j+1]) && isHex(s[j+2]) {
			v := unhex(s[j+1])<<4 | unhex(s[j+2])
			if v < 0x80 {
				break
			}
			run = append(run, v)
			j += 3
		}
		if utf8.Valid(run) {
			// U+FFFD stays escaped, as System.Uri keeps it (and escapes one written as is)
			for k := 0; k < len(run); {
				r, size := utf8.DecodeRune(run[k:])
				if r == utf8.RuneError {
					b.WriteString(s[i+3*k : i+3*(k+size)])
				} else {
					b.Write(run[k : k+size])
				}
				k += size
			}
		} else {
			b.WriteString(s[i:j])
		}
		i = j
	}
	return b.String()
}

func unhex(c byte) byte {
	switch {
	case c >= '0' && c <= '9':
		return c - '0'
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10
	}
	return c - 'A' + 10
}

// absoluteURL parses a page URL with its own scheme and host; nil for anything else.
func absoluteURL(s string) *url.URL {
	if s == "" {
		return nil
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme == "" || u.Host == "" && u.Opaque == "" && !strings.EqualFold(u.Scheme, "file") {
		return nil
	}
	return u
}

// isAbsoluteLink: a link with its own scheme ("https://…", "mailto:…", "file:…"). "/path" and "//host/path"
// are relative to the page.
func isAbsoluteLink(link string) bool {
	u, err := url.Parse(strings.TrimSpace(link))
	return err == nil && u.Scheme != ""
}
