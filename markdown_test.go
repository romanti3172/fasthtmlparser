package fasthtmlparser

import (
	"fmt"
	"math/rand"
	"os"
	"strings"
	"testing"
	"time"
)

// The API tests of MarkdownTests.cs, the hardening tests of MarkdownHardeningTests.cs and the saved Markdown of the
// test pages of MarkdownCrossCheckTests.cs (z3l.FastHtmlParser).

func TestMarkdownOfATagIsTheTagWithItsContent(t *testing.T) {
	doc := Parse(`<div id="d"><h2>Title</h2><p>Some <a href="/x">link</a> and <img src="i.png" alt="pic"></p>
<ul><li>a</li><li>b</li></ul>
<table><tr><th>k</th><th>v</th></tr><tr><td>1</td><td>2</td></tr></table><br></div>`)

	last := func(tag Tag) *Node {
		all := doc.FindAll(By(tag))
		return all[len(all)-1]
	}
	for _, c := range []struct {
		node *Node
		want string
	}{
		{doc.Find(By(TagH2)), "## Title"},
		{doc.Find(By(TagA)), "[link](/x)"},
		{doc.Find(By(TagImg)), "![pic](i.png)"},
		{doc.Find(By(TagP)), "Some [link](/x) and ![pic](i.png)"},
		{doc.Find(By(TagUl)), "- a\n- b"},
		{last(TagLi), "- b"},
		{doc.Find(By(TagTable)), "| k | v |\n| --- | --- |\n| 1 | 2 |"},
		{last(TagTd), "2"},
		{doc.Find(By(TagBr)), ""},
	} {
		if got := c.node.Markdown(); got != c.want {
			t.Errorf("<%s>: got %q, want %q", c.node.Name(), got, c.want)
		}
	}

	// the document is the sum of its parts
	if got, want := doc.Markdown(), doc.Find(By(TagDiv)).Markdown(); got != want {
		t.Errorf("document %q, div %q", got, want)
	}
	if !strings.HasPrefix(doc.Markdown(), "## Title\n\nSome [link](/x)") {
		t.Errorf("document: %q", doc.Markdown())
	}
}

func TestMarkdownOfNothing(t *testing.T) {
	var node *Node
	var doc *Document
	for i, got := range []string{
		node.Markdown(), node.MarkdownWith(MarkdownOptions{NoLinks: true}), doc.Markdown(), doc.MarkdownWith(MarkdownOptions{}),
		HTMLToMarkdown(""), HTMLToMarkdown("<br/>"), HTMLToMarkdown(" \n "), HTMLToMarkdown("<!-- only a comment -->"),
		Parse("").Markdown(), Parse("<p><!-- c --></p>").Find(By(TagComment)).Markdown(),
	} {
		if got != "" {
			t.Errorf("%d: %q", i, got)
		}
	}
}

func TestMarkdownLinksAndImagesAreAbsoluteWhenThePageHasAURL(t *testing.T) {
	const html = "<a href='/a?x=1&amp;y=2'>root</a> <a href='b.html'>relative</a> <img src='i.png'> <a href='https://other.example/x'>other</a> <a href='#top'>top</a> <a href='#'>none</a>"

	doc := ParseWithURL(html, "https://example.com/dir/page.html")
	markdown := doc.Markdown()
	want := "[root](https://example.com/a?x=1&y=2) [relative](https://example.com/dir/b.html) ![](https://example.com/dir/i.png) " +
		"[other](https://other.example/x) [top](https://example.com/dir/page.html#top) none"
	if markdown != want {
		t.Errorf("got  %q\nwant %q", markdown, want)
	}

	// the same addresses as Href and Src
	for _, link := range doc.FindAll(By(TagA))[:4] {
		if !strings.Contains(markdown, "]("+link.Href()+")") {
			t.Errorf("no %q in %q", link.Href(), markdown)
		}
	}
	if src := doc.Find(By(TagImg)).Src(); !strings.Contains(markdown, "![]("+src+")") {
		t.Errorf("no %q in %q", src, markdown)
	}

	// without a page URL the addresses stay as written
	if got, want := HTMLToMarkdown(html), "[root](/a?x=1&y=2) [relative](b.html) ![](i.png) [other](https://other.example/x) [top](#top) none"; got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// A link that is a plain path is made absolute by putting it after the address of the site or of the folder of the
// page, any other one as Href resolves it: both ways have to give the same address for every link and page URL.
func TestMarkdownLinksAreTheAddressesOfHref(t *testing.T) {
	pages := []string{
		"https://example.com", "https://example.com/", "https://example.com/dir/page.html", "https://example.com/dir/",
		"https://example.com/a/b/c?q=1#frag", "http://EXAMPLE.com:8080/Dir/Page", "https://example.com/caf%C3%A9/my%20page.html",
		"https://example.com/dir/(x)/page", "https://user@example.com/a/", "file:///C:/dir/page.html", "about:blank", "not a url", "",
	}
	links := []string{
		"b.html", "/a/b", "a/b/c.html?x=1&y=2#top", "/", "/a/", "a", "a.b.c/d-e_f~g", "/search?q=a+b,c;d", "x#f", "/a?b#c",
		"page-2.html", "catalogue/category/books_1/index.html", "media/cache/2c/da/2cdad67c44b002e7ead0cc35693c0e8b.jpg",
		// not plain paths: these are resolved by Href
		"../up.html", "./here.html", "a/../b", "a/./b", "/a/.hidden", "a//b", "//other.example/x", "?q=1", "#top", "a.", "a./b", "a?", "a#",
		"a%20b", "a b", "a:b", "mailto:x@y.z", "tel:+1-234", "HTTPS://Other.example/X", "ftp://f.example/a", "/a\\b", "é", "a(b)c", "a.?b", "a.#b",
		"/a/b/", "A/B", "0", "~user/x", "a=b", "a&b", "-a", "_a", ".a", "..a",
	}

	for _, page := range pages {
		var html strings.Builder
		for _, link := range links {
			fmt.Fprintf(&html, "<a href=\"%s\">x</a> <img src=\"%s\">\n", link, link)
		}

		doc := ParseWithURL(html.String(), page)
		lines := strings.FieldsFunc(doc.Markdown(), func(r rune) bool { return r == ' ' || r == '\n' })
		anchors := doc.FindAll(By(TagA))
		images := doc.FindAll(By(TagImg))
		if len(lines) != 2*len(links) {
			t.Fatalf("%s: %d parts for %d links: %q", page, len(lines), len(links), lines)
		}

		escape := strings.NewReplacer(" ", "%20", "\\", "%5C")
		for i, link := range links {
			// an address is written with "%20" for a space and without unpaired parentheses
			if want := "[x](" + escape.Replace(anchors[i].Href()) + ")"; lines[2*i] != want {
				t.Errorf("%s on %s: %q, Href %q", link, page, lines[2*i], want)
			}
			if want := "![](" + escape.Replace(images[i].Src()) + ")"; lines[2*i+1] != want {
				t.Errorf("%s on %s: %q, Src %q", link, page, lines[2*i+1], want)
			}
		}
	}
}

func TestMarkdownOptions(t *testing.T) {
	doc := Parse("<p>See <a href=\"/a\" title=\"t\">the <b>link</b></a> and <img src=\"i.png\" alt=\"pic\">.</p><a href=\"/c\"><img src=\"c.png\"></a>")

	for _, c := range []struct {
		got, want string
	}{
		{doc.Markdown(), "See [the **link**](/a \"t\") and ![pic](i.png).\n\n[![](c.png)](/c)"},
		{doc.MarkdownWith(MarkdownOptions{NoLinks: true}), "See the **link** and ![pic](i.png).\n\n![](c.png)"},
		{doc.MarkdownWith(MarkdownOptions{NoImages: true}), "See [the **link**](/a \"t\") and ."},
		{doc.MarkdownWith(MarkdownOptions{NoLinks: true, NoImages: true}), "See the **link** and ."},
		{doc.Find(By(TagP)).MarkdownWith(MarkdownOptions{NoLinks: true, NoImages: true}), "See the **link** and ."},
		{HTMLToMarkdownWith("<a href=\"/a\">a</a><img src=\"i.png\">", MarkdownOptions{NoLinks: true, NoImages: true}), "a"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

func TestMarkdownOfTheHeadIsEmptyButATitleAskedForGivesItsText(t *testing.T) {
	doc := Parse("<html><head><title>The &amp; title</title><script>var x;</script></head><body><p>body</p></body></html>")

	if got := doc.Markdown(); got != "body" {
		t.Errorf("document: %q", got)
	}
	if got := doc.Find(By(TagHead)).Markdown(); got != "" {
		t.Errorf("head: %q", got)
	}
	if got := doc.Find(By(TagTitle)).Markdown(); got != "The & title" {
		t.Errorf("title: %q", got)
	}
}

func TestMarkdownMakesNoObjectPerTag(t *testing.T) {
	// 2000 tags and no links: the result and little else
	doc := Parse(strings.Repeat("<div class=\"row\"><b>bold</b> <i>text</i> &amp; <span>more</span></div>\n", 400))
	expected := doc.Markdown()

	allocs := testing.AllocsPerRun(20, func() {
		if doc.Markdown() != expected {
			t.Fatal("not the same Markdown again")
		}
	})
	if allocs > 2 {
		t.Errorf("%.1f allocations per conversion", allocs)
	}
}

// ----- the test pages -----

var markdownFixtures = [][2]string{
	{"quotes/page1", "https://quotes.toscrape.com/"},
	{"quotes/page2", "https://quotes.toscrape.com/page/2/"},
	{"quotes/author-einstein", "https://quotes.toscrape.com/author/Albert-Einstein/"},
	{"quotes/tag-love", "https://quotes.toscrape.com/tag/love/"},
	{"quotes/tableful", "https://quotes.toscrape.com/tableful/"},
	{"quotes/login", "https://quotes.toscrape.com/login"},
	{"books/index", "https://books.toscrape.com/"},
	{"books/category-mystery", "https://books.toscrape.com/catalogue/category/books/mystery_3/index.html"},
	{"books/product-light-in-the-attic", "https://books.toscrape.com/catalogue/a-light-in-the-attic_1000/index.html"},
	{"webscraper/allinone", "https://webscraper.io/test-sites/e-commerce/allinone"},
	{"webscraper/laptops", "https://webscraper.io/test-sites/e-commerce/static/computers/laptops"},
	{"webscraper/product-31", "https://webscraper.io/test-sites/e-commerce/static/product/31"},
	{"webscraper/tables", "https://webscraper.io/test-sites/tables"},
	{"webscraper/pagination", "https://webscraper.io/test-sites/pagination"},
}

func readFixture(t *testing.T, name string) string {
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// The page as Markdown is what the .NET version saved next to it (tests/z3l.FastHtmlParser.Tests/Fixtures/*.md).
func TestMarkdownOfTheTestPagesIsTheSavedOne(t *testing.T) {
	for _, f := range markdownFixtures {
		html := readFixture(t, f[0]+".html")
		saved := strings.TrimRight(strings.ReplaceAll(readFixture(t, f[0]+".md"), "\r\n", "\n"), "\n")
		if got := ParseWithURL(html, f[1]).Markdown(); got != saved {
			t.Errorf("%s:\n%s", f[0], firstDifference(got, saved))
		}
	}
}

// ----- hostile, broken and random markup: linear time, a result in proportion to the page, no panic -----

const markdownMany = 100_000

var hostileMarkdown = map[string]func() string{
	"deep quotes": func() string {
		return strings.Repeat("<blockquote>", markdownMany) + "x" + strings.Repeat("</blockquote>", markdownMany)
	},
	"deep lists":           func() string { return strings.Repeat("<ul><li>", markdownMany) + "x" },
	"deep lists with text": func() string { return strings.Repeat("<ol start=999999999><li>a", markdownMany) },
	"deep definitions":     func() string { return strings.Repeat("<dl><dd>a", markdownMany) },
	"deep bold":            func() string { return strings.Repeat("<b>", markdownMany) + "x" + strings.Repeat("</b>", markdownMany) },
	"deep divs": func() string {
		return strings.Repeat("<div>", markdownMany) + "x" + strings.Repeat("</div>", markdownMany)
	},
	"headings in headings":   func() string { return strings.Repeat("<h1>", markdownMany) + "x" },
	"pairs over many blocks": func() string { return "<b><i><del><q><sub><sup><a href=x>" + strings.Repeat("<p>a</p>", markdownMany) },
	"unclosed links":         func() string { return strings.Repeat("<a href=x>y", markdownMany) },
	"line breaks": func() string {
		return strings.Repeat("<br>", markdownMany) + "x" + strings.Repeat("<p><br>a<br></p>", markdownMany)
	},
	"stray end tags":                func() string { return strings.Repeat("</div></p></b>", markdownMany) },
	"special chars":                 func() string { return strings.Repeat("&amp;*_[]`<~|\\#-+>1.", markdownMany) },
	"special chars at block starts": func() string { return strings.Repeat("<p># - + > 1. ===</p><li>---</li>", markdownMany) },
	"code spans":                    func() string { return strings.Repeat("<code>`</code><code>a|b</code>", markdownMany) },
	"long runs of backticks": func() string {
		return "<code>" + strings.Repeat("`", markdownMany) + "</code><pre>" + strings.Repeat("`", markdownMany) + "\n" + strings.Repeat("`\n", markdownMany) + "</pre>"
	},
	"pre in pre":       func() string { return strings.Repeat("<pre>", markdownMany) + "x" },
	"a table per cell": func() string { return strings.Repeat("<table><tr><td>", markdownMany/4) + "x" },
	"many rows":        func() string { return "<table>" + strings.Repeat("<tr><td>a<td>b", markdownMany) + "</table>" },
	"wide cells":       func() string { return strings.Repeat("<table><tr><td colspan=1000>a<td>b</table>", markdownMany/10) },
	"wide and tall cells": func() string {
		return "<table><tr>" + strings.Repeat("<td rowspan=65534 colspan=1000>a", 50) + strings.Repeat("<tr><td>c", markdownMany) + "</table>"
	},
	"a tall cell in every row": func() string {
		return "<table>" + strings.Repeat("<tr><td rowspan=65534>a<td>b", markdownMany/10) + "</table>"
	},
	"rows of growing width": func() string {
		var b strings.Builder
		b.WriteString("<table>")
		for n := 1; n <= 400; n++ {
			b.WriteString("<tr>" + strings.Repeat("<td>a", n))
		}
		return b.String() + "</table>"
	},
	"lists in cells": func() string {
		return "<table><tr><td>a<td>" + strings.Repeat("<ul><li>x", markdownMany/10) + "</table>"
	},
	"captions": func() string {
		return "<table>" + strings.Repeat("<caption>c</caption>", markdownMany) + "<tr><td>a<td>b</table>"
	},
	"images": func() string { return strings.Repeat("<img src='a b(c' alt='[x]' title='\"t\"'>", markdownMany) },
	"long attribute values": func() string {
		return "<a href=\"" + strings.Repeat("a(", markdownMany) + "\" title=\"" + strings.Repeat("\"\\", markdownMany) + "\">x</a>"
	},
}

func TestMarkdownOfHostileMarkupTakesLinearTime(t *testing.T) {
	for name, build := range hostileMarkdown {
		html := build()
		doc := Parse(html)

		// Milliseconds when linear, under a second on a slow CI runner; the test does not wait for a quadratic run.
		done := make(chan [2]string, 1)
		go func() { done <- [2]string{doc.Markdown(), doc.Markdown()} }()
		var result [2]string
		select {
		case result = <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("not converted twice in 10 s: %s", name)
		}

		// What a page can grow by most is the prefix of nested quotes and lists, at most 64 chars before every line,
		// also before the blank line between two paragraphs: some 130 chars for "<p>x".
		if len(result[0]) > 40*len(html)+4096 {
			t.Errorf("%s: %d bytes of HTML gave %d of Markdown", name, len(html), len(result[0]))
		}
		if result[0] != result[1] {
			t.Errorf("%s: not the same Markdown the second time", name)
		}
	}
}

func TestMarkdownIndentsDeepNestingUpToALimit(t *testing.T) {
	// 40 lists in each other: the first 32 are indented by two chars each, the rest stay at that depth
	lines := strings.Split(HTMLToMarkdown(strings.Repeat("<ul><li>level", 40)), "\n")
	if len(lines) != 40 {
		t.Fatalf("%d lines", len(lines))
	}
	for i, want := range map[int]string{
		0:  "- level",
		31: strings.Repeat(" ", 62) + "- level",
		32: strings.Repeat(" ", 64) + "level",
		39: strings.Repeat(" ", 64) + "level",
	} {
		if lines[i] != want {
			t.Errorf("line %d: %q", i, lines[i])
		}
	}

	// lists numbered from 999,999,999: eleven chars each, so five of them fit
	wide := HTMLToMarkdown(strings.Repeat("<ol start=999999999><li>n", 8) + strings.Repeat("<br>line", 3))
	for _, line := range strings.Split(wide, "\n") {
		if len(line) > 64+16 {
			t.Errorf("a line of %d chars: %q", len(line), line)
		}
	}
	if !strings.Contains(wide, strings.Repeat(" ", 44)+"999999999. n") {
		t.Errorf("%q", wide)
	}
}

func TestMarkdownOfHostileMarkupKeepsItsText(t *testing.T) {
	// what is too deep to be indented or too wide to be a table is still there
	if got := HTMLToMarkdown(strings.Repeat("<blockquote><ul><li>", 5000) + "the text"); !strings.Contains(got, "the text") {
		t.Error("deep: no text")
	}
	if got := HTMLToMarkdown(strings.Repeat("<table><tr><td colspan=1000>a<td>b</table>", 5000) + "the text"); !strings.Contains(got, "the text") {
		t.Error("wide: no text")
	}

	wide := HTMLToMarkdown("<table><tr>" + strings.Repeat("<td rowspan=65534 colspan=1000>a", 50) + strings.Repeat("<tr><td>cell", 1000) + "</table>")
	if n := strings.Count(wide, "cell"); n != 1000 {
		t.Errorf("%d cells", n)
	}
}

func checkMarkdownEnds(t *testing.T, markdown, source string) {
	t.Helper()
	if strings.HasPrefix(markdown, "\n") || strings.HasSuffix(markdown, "\n") || strings.HasSuffix(markdown, " ") {
		t.Fatalf("a line break or a space at an end: %q\nof %q", markdown, source)
	}
}

func TestMarkdownOfAPageCutAnywhere(t *testing.T) {
	// a page that was not loaded to its end, cut inside a tag, an attribute, an entity, a table
	for _, f := range markdownFixtures {
		html := readFixture(t, f[0]+".html")
		random := rand.New(rand.NewSource(int64(len(html))))
		for n := 0; n < 60; n++ {
			cut := html[:random.Intn(len(html))]
			checkMarkdownEnds(t, HTMLToMarkdown(cut), f[0])
		}
	}
}

var markdownPieces = []string{
	"<div>", "</div>", "<p>", "</p>", "<h1>", "</h1>", "<h3>", "</h3>", "<blockquote>", "</blockquote>",
	"<ul>", "</ul>", "<ol>", "</ol>", "<li>", "</li>", "<dl>", "<dt>", "<dd>", "</dl>", "<pre>", "</pre>", "<hr>", "<br>",
	"<b>", "</b>", "<i>", "</i>", "<del>", "</del>", "<a href=\"/u\">", "<a href='x y(z'>", "</a>", "<code>", "</code>",
	"<span>", "</span>", "<q>", "</q>", "<sub>", "</sub>", "<img src=\"i.png\" alt=\"a]b\">", "<input type=checkbox>",
	"<table>", "</table>", "<tr>", "</tr>", "<td>", "</td>", "<th>", "<td colspan=3 rowspan=2>", "<caption>", "<thead>", "</thead>",
	"<script>", "</script>", "<!-- c -->", "<svg>", "</svg>", "<x-y>", "</x-y>", "<", ">", "</", "<a href=",
	"text", " ", "\n", "word ", "1. ", "- ", "# ", "> ", "*", "_", "`", "[x]", "(y)", "|", "~~", "\\", "&amp;", "&lt;b&gt;", "&#42;", "&nbsp;", "---", "é", "日本", "😀",
}

func TestMarkdownOfRandomMarkup(t *testing.T) {
	random := rand.New(rand.NewSource(20261120))
	var html strings.Builder

	for n := 0; n < 4000; n++ {
		html.Reset()
		length := 1 + random.Intn(79)
		for i := 0; i < length; i++ {
			html.WriteString(markdownPieces[random.Intn(len(markdownPieces))])
		}

		source := html.String()
		doc := Parse(source)
		markdown := doc.Markdown()

		// no line break at the ends, no line that ends with a space other than the two of a line break
		checkMarkdownEnds(t, markdown, source)
		if !strings.Contains(markdown, "```") { // the lines of a code block are as they are written in the page
			for _, line := range strings.Split(markdown, "\n") {
				if strings.HasSuffix(line, " ") && !strings.HasSuffix(line, "  ") || strings.HasSuffix(line, "   ") {
					t.Fatalf("a line ends with spaces: [%s]\n%q", line, source)
				}
			}
		}

		// every tag gives the same Markdown again (nothing is left over from one conversion to the next)
		for i := 0; i < min(5, doc.Len()); i++ {
			if a, b := doc.Node(i).Markdown(), doc.Node(i).Markdown(); a != b {
				t.Fatalf("tag %d: %q, then %q\n%q", i, a, b, source)
			}
		}
	}
}
