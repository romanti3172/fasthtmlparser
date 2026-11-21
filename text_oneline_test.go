package fasthtmlparser

import "testing"

// Text is the visible text in one line, as jsoup's text(): <br>, blocks and cells separate words, inline tags do not,
// whitespace collapses, <pre> keeps its whitespace (the same cases as TextOneLineTests of the .NET version).
func TestTextIsOneLine(t *testing.T) {
	cases := []struct{ html, text string }{
		{"line1<br>line2", "line1 line2"},
		{"line1<br><br><br>line2", "line1 line2"},
		{"line1 <br> line2", "line1 line2"},
		{"line1<BR/>line2", "line1 line2"},
		{"<p>a</p><p>b</p>", "a b"},
		{"<ul><li>a</li><li>b</li></ul>", "a b"},
		{"<table><tr><td>Price</td><td>100</td></tr></table>", "Price 100"},
		{"<h1>Title</h1>text", "Title text"},
		{"a<span>b</span>c", "abc"},
		{"<a href=x>link</a>text", "linktext"},
		{"a<my-widget>b</my-widget>", "ab"},
		{"a\nb", "a b"},
		{"a\r\n\t  b", "a b"},
		{"a<!-- c -->b", "ab"},
		{"<p>a</p><script>x()</script><p>b</p>", "a b"},
		{"a &amp; b", "a & b"},
		{"x<pre>a\n  b</pre>y", "x a\n  b y"},
	}
	for _, c := range cases {
		div := Parse("<div>" + c.html + "</div>").Find(By(TagDiv))
		if got := div.Text(); got != c.text {
			t.Errorf("%q: %q, want %q", c.html, got, c.text)
		}
		if !div.isText(c.text) {
			t.Errorf("%q: IsText(%q) is false", c.html, c.text)
		}
	}
	doc := Parse("<span>a\n   b</span><pre>c\n  d</pre><textarea>e\n  f</textarea>")
	for _, c := range []struct {
		tag  Tag
		text string
	}{{TagSpan, "a b"}, {TagPre, "c\n  d"}, {TagTextarea, "e\n  f"}} {
		if got := doc.Find(By(c.tag)).Text(); got != c.text {
			t.Errorf("<%v>: %q, want %q", c.tag, got, c.text)
		}
	}
}
