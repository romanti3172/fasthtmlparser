package fasthtmlparser

import "testing"

// Relative links with chars that net/url escapes anew or refuses resolve as System.Uri resolves them in the .NET
// version: the link stays as it is written. The expected values are what .NET 10 gives.
func TestHrefKeepsTheLinkAsWritten(t *testing.T) {
	const page = "https://Example.com:443/catalog/page-1.html?sort=asc#top"
	for _, c := range [][2]string{
		{"/a b/c(d)", "https://example.com/a b/c(d)"},
		{"a b%2Fc(d)", "https://example.com/catalog/a b%2Fc(d)"},
		{"/%7e(x) y", "https://example.com/~(x) y"},
		{"./x y/../z(1)", "https://example.com/catalog/z(1)"},
		{"/café_(film)", "https://example.com/café_(film)"},
		{"/caf%C3%A9 (x)", "https://example.com/café (x)"},
		{"a b/c!d*e'f[g]", "https://example.com/catalog/a b/c!d*e'f[g]"},
		{"//other.example/a b(c)", "https://other.example/a b(c)"},
		{"/a b?x=(1)#y(2) z", "https://example.com/a b?x=(1)#y(2) z"},
		{"/a\"b<c>d^e`f{g|h}i", "https://example.com/a\"b<c>d^e`f{g|h}i"},
		{"/a\\b?c\\d#e\\f", "https://example.com/a/b?c\\d#e\\f"},
		{"/a%zz b", "https://example.com/a%25zz b"},
		{"100%", "https://example.com/catalog/100%25"},
		{"/a%28b c", "https://example.com/a%28b c"},
		{"java script:alert(1)", "https://example.com/catalog/java script:alert(1)"},
		{"jav\tascript:alert(1)", "https://example.com/catalog/jav\tascript:alert(1)"},
		{"jav\nascript:alert(1)", "https://example.com/catalog/jav\nascript:alert(1)"},
		{"\x0e javascript:alert(1)", "https://example.com/catalog/\x0e javascript:alert(1)"},
		{"/a\x01b(c) d", "https://example.com/a\x01b(c) d"},
		// the fragment is the link's, an empty one included (net/url keeps the page's for "#")
		{"#", "https://example.com/catalog/page-1.html?sort=asc#"},
		{"?q=1#", "https://example.com/catalog/page-1.html?q=1#"},
		{"a#", "https://example.com/catalog/a#"},
		{"#x", "https://example.com/catalog/page-1.html?sort=asc#x"},
	} {
		if got := correctLink(c[0], page, absoluteURL(page)); got != c[1] {
			t.Errorf("%q: got %q, want %q", c[0], got, c[1])
		}
	}
}
