package fasthtmlparser

import (
	"math/rand"
	"strings"
	"testing"
	"time"
)

// Sanitize: the exact result for the usual cases and for known XSS vectors (SanitizerTests.cs of the .NET version),
// hostile markup in linear time (ArticleAndSanitizerHardeningTests.cs), and random broken markup: the result has
// only allowed tags and attributes and safe URLs, and sanitizing it again changes nothing.

var sanitizeKnownCases = [][2]string{
	{"<script>alert(1)</script>hello", "hello"},
	{"<img src=x onerror=alert(1)>", "<img src=\"x\">"},
	{"<a href=\"javascript:alert(1)\">x</a>", "<a>x</a>"},
	{"<a href=\"JaVaScRiPt:alert(1)\">x</a>", "<a>x</a>"},
	{"<a href=\"jav&#x09;ascript:alert(1)\">x</a>", "<a>x</a>"},
	{"<a href=\"jav&#x0A;ascript:alert(1)\">x</a>", "<a>x</a>"},
	{"<a href=\" &#14; javascript:alert(1)\">x</a>", "<a>x</a>"},
	{"<a href=\"java script:alert(1)\">x</a>", "<a>x</a>"},
	{"<a href=\"&#106;&#97;&#118;&#97;&#115;&#99;&#114;&#105;&#112;&#116;&#58;alert(1)\">x</a>", "<a>x</a>"},
	{"<a href=\"vbscript:msgbox(1)\">x</a>", "<a>x</a>"},
	{"<a href=\"data:text/html;base64,PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg==\">x</a>", "<a>x</a>"},
	{"<svg><style><img src=x onerror=alert(1)></style></svg>", ""},
	{"<svg onload=alert(1)><circle r=1></circle></svg>after", "after"},
	{"<math><mtext><table><mglyph><style><img src=x onerror=alert(1)>", ""},
	{"<noscript><p title=\"</noscript><img src=x onerror=alert(1)>\"></noscript>", ""},
	{"<template><img src=x onerror=1></template>t", "t"},
	{"<title><img src=x onerror=alert(1)></title><style>*{}</style><xmp><script>alert(1)</script></xmp>", ""},
	{"<iframe src=\"https://evil\"></iframe><iframe srcdoc=\"<script>alert(1)</script>\"></iframe>x", "x"},
	{"<form action=\"x\"><input name=a><button>Go</button></form>after", "after"},
	{"<object data=\"x.swf\"></object><embed src=\"x.swf\">e", "e"},
	{"<base href=\"https://evil/\"><meta http-equiv=\"refresh\" content=\"0;url=javascript:alert(1)\"><link rel=stylesheet href=x>", ""},
	{"<div onmouseover=\"alert(1)\" ONCLICK=x OnFocus=y>t</div>", "<div>t</div>"},
	{"<img src=1 alt=\"x`onerror=alert(1)`\">", "<img src=\"1\" alt=\"x`onerror=alert(1)`\">"},
	{"<img src=\"a\" alt='\"><script>alert(1)</script>'>", "<img src=\"a\" alt=\"&quot;&gt;&lt;script&gt;alert(1)&lt;/script&gt;\">"},
	{"<p title=\"a\nb\" title=\"second\">x</p>", "<p title=\"a\nb\">x</p>"},
	{"<!-- <img src=x onerror=alert(1)> -->c", "c"},
	{"<![CDATA[<img src=x onerror=alert(1)>]]>d", "<img src=\"x\">]]&gt;d"},
	{"a < b > c &amp; &lt;script&gt; &copy; &nbsp;x", "a &lt; b &gt; c &amp; &lt;script&gt; © &nbsp;x"},
	{"<b>unclosed <i>tags", "<b>unclosed <i>tags</i></b>"},
	{"<b><i>bold italic</b> rest</i>", "<b><i>bold italic</i></b> rest"},
	{"<p>one<p>two", "<p>one</p><p>two</p>"},
	{"<ul><li>a<li>b</ul>", "<ul><li>a</li><li>b</li></ul>"},
	{"<table><tr><td>1<td>2</table>", "<table><tr><td>1</td><td>2</td></tr></table>"},
	{"<font color=red face=x size=1>red</font> <center>c</center>", "<font color=\"red\" face=\"x\" size=\"1\">red</font> <center>c</center>"},
	{"<x-widget>custom</x-widget>", "custom"},
	{"<img src=\"x\" <script>", ""},
	{"text <img src=x onerror=alert(1)", "text "},
	{"</p></div>stray end tags</b>", "stray end tags"},
	{"<br/><hr/><wbr>", "<br><hr><wbr>"},
	{"<div/>x", "<div></div>x"},
}

func TestSanitizeKnownCases(t *testing.T) {
	for _, c := range sanitizeKnownCases {
		if got := SanitizeHTML(c[0]); got != c[1] {
			t.Errorf("%q:\n  got  %q\n  want %q", c[0], got, c[1])
		}
	}
}

func expectSanitized(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("\n  got  %q\n  want %q", got, want)
	}
}

func TestSanitizeURLsRelativeAndAllowedSchemesStay(t *testing.T) {
	expectSanitized(t,
		SanitizeHTML("<a href=\"/rel/path\">r</a><a href=#top>h</a><a href=?q=1>q</a><a href=\"mailto:a@b.c\">m</a>"+
			"<a href=\"tel:+123\">t</a><a href=\"https://ok.com/a?b=1&amp;c=2\">ok</a>"),
		"<a href=\"/rel/path\">r</a><a href=\"#top\">h</a><a href=\"?q=1\">q</a><a href=\"mailto:a@b.c\">m</a>"+
			"<a href=\"tel:+123\">t</a><a href=\"https://ok.com/a?b=1&amp;c=2\">ok</a>")
}

func TestSanitizeURLsAreMadeAbsoluteWithThePageURL(t *testing.T) {
	doc := ParseWithURL("<a href=\"../x?a=1&amp;b=2\">x</a><img src=\"i.png\" srcset=\"s.png 1x, //cdn.example.com/b.png 2x\">", "https://example.com/blog/post/")
	expectSanitized(t, doc.Sanitize(),
		"<a href=\"https://example.com/blog/x?a=1&amp;b=2\">x</a><img src=\"https://example.com/blog/post/i.png\" "+
			"srcset=\"https://example.com/blog/post/s.png 1x, https://cdn.example.com/b.png 2x\">")
	relative := NewSanitizeOptions()
	relative.AbsoluteURLs = false
	expectSanitized(t, doc.SanitizeWith(relative),
		"<a href=\"../x?a=1&amp;b=2\">x</a><img src=\"i.png\" srcset=\"s.png 1x, //cdn.example.com/b.png 2x\">")
}

func TestSanitizeSrcsetLosesOnlyTheBadCandidates(t *testing.T) {
	expectSanitized(t, SanitizeHTML("<img srcset=\"a.png 1x, javascript:alert(1) 2x, b.png 3x\">"), "<img srcset=\"a.png 1x, b.png 3x\">")
	expectSanitized(t, SanitizeHTML("<img srcset=\"javascript:alert(1) 2x\">"), "<img>")
}

func TestSanitizeDataImagesOnlyWhenAllowed(t *testing.T) {
	const html = "<img src=\"data:image/png;base64,iVBORw0KGgo=\"><img src=\"data:image/svg+xml;base64,PHN2Zz4=\">"
	expectSanitized(t, SanitizeHTML(html), "<img><img>")
	options := NewSanitizeOptions()
	options.AllowDataImages = true
	expectSanitized(t, SanitizeHTMLWith(html, options), "<img src=\"data:image/png;base64,iVBORw0KGgo=\"><img>")
}

func TestSanitizeStylesKeepOnlyPlainAllowedDeclarations(t *testing.T) {
	expectSanitized(t,
		SanitizeHTML("<p style=\"color:red;background:url(javascript:alert(1));width:expression(alert(1));font-family: 'Times New Roman';position:fixed\">s</p>"),
		"<p style=\"color: red; font-family: 'Times New Roman'\">s</p>")
	expectSanitized(t, SanitizeHTML("<p style=\"color:\\72 ed; behavior:url(x.htc); -moz-binding:url(x)\">s</p>"), "<p>s</p>")
	expectSanitized(t, SanitizeHTML("<p style=\"color: red /* */\">s</p>"), "<p>s</p>")
	expectSanitized(t, SanitizeHTML("<p style=\"background-image: image-set('x.png' 1x)\">s</p>"), "<p>s</p>")
	noStyle := NewSanitizeOptions()
	noStyle.AllowedAttributes.Remove("style")
	expectSanitized(t, SanitizeHTMLWith("<p style=\"color:red\">s</p>", noStyle), "<p>s</p>")
}

func TestSanitizeAttributesFirstOfTheSameNameIsKeptInLowerCase(t *testing.T) {
	expectSanitized(t, SanitizeHTML("<div ID=a id=b class=c CLASS=d>t</div>"), "<div id=\"a\" class=\"c\">t</div>")
}

func TestSanitizeOptionsChangeWhatIsKept(t *testing.T) {
	options := NewSanitizeOptions()
	options.AllowDataAttributes = true
	options.LinkRel = "nofollow noopener"
	options.AllowedTags.Add("iframe")
	options.AllowedAttributes.Add("allowfullscreen")
	options.AllowedTags.Remove("b")
	expectSanitized(t,
		SanitizeHTMLWith("<iframe src=\"https://www.youtube.com/embed/x\" allowfullscreen srcdoc=\"<b>\"></iframe><b>bold</b>"+
			"<span data-id=7 onclick=x>s</span><a href=/x rel=author>l</a><a rel=author>no href</a>", options),
		"<iframe src=\"https://www.youtube.com/embed/x\" allowfullscreen></iframe>bold<span data-id=\"7\">s</span>"+
			"<a href=\"/x\" rel=\"nofollow noopener\">l</a><a>no href</a>")

	// what is removed with its content keeps its text when it is taken out of the set
	keepText := NewSanitizeOptions()
	keepText.RemovedWithContent.Remove("button")
	expectSanitized(t, SanitizeHTMLWith("<button>Go</button>", keepText), "Go")

	// a set filled by hand, in any case, is read as one that ignores case
	mixed := NewSanitizeOptions()
	mixed.AllowedTags["IFRAME"] = struct{}{}
	mixed.RemovedWithContent.Remove("IFrame")
	expectSanitized(t, SanitizeHTMLWith("<IFrame SRC=\"https://a.b/\"></IFrame>", mixed), "<iframe src=\"https://a.b/\"></iframe>")
}

func TestSanitizeForbiddenTagsAreNeverWrittenEvenWhenAllowed(t *testing.T) {
	options := NewSanitizeOptions()
	options.AllowedTags.Add("script", "style", "svg", "math", "template", "noscript", "xmp", "plaintext", "base", "meta", "link")
	options.AllowedAttributes.Add("onclick", "srcdoc")
	expectSanitized(t,
		SanitizeHTMLWith("<script>alert(1)</script><style>p{}</style><svg><g></g></svg><p onclick=x srcdoc=y>x</p>", options),
		"<p>x</p>")
}

func TestSanitizeATagGivesTheTagWithItsContentADocumentAllOfIt(t *testing.T) {
	doc := Parse("<html><body><div id=a onclick=x><p>one</p><script>x</script></div><p>two</p></body></html>")
	expectSanitized(t, doc.Find(By(TagDiv)).Sanitize(), "<div id=\"a\"><p>one</p></div>")
	expectSanitized(t, doc.Sanitize(), "<div id=\"a\"><p>one</p></div><p>two</p>")
	var node *Node
	var none *Document
	expectSanitized(t, node.Sanitize(), "")
	expectSanitized(t, none.Sanitize(), "")
	expectSanitized(t, SanitizeHTML(""), "")
}

// The examples of the README.
func TestSanitizeReadmeExamples(t *testing.T) {
	expectSanitized(t, SanitizeHTML("<p onclick=\"steal()\">Hi <script>alert(1)</script><a href=\"javascript:x()\">me</a></p>"), "<p>Hi <a>me</a></p>")
	expectSanitized(t, SanitizeHTML("<b onclick=\"x()\">bold</b>"), "<b>bold</b>")
	options := NewSanitizeOptions()
	options.LinkRel = "nofollow"
	expectSanitized(t, ParseWithURL("<a href=/x>x</a>", "https://example.com/post").SanitizeWith(options),
		"<a href=\"https://example.com/x\" rel=\"nofollow\">x</a>")
}

// A page that starts with "<?xml" is sanitized as HTML: the <p> before the <div> is ended as a browser ends it.
func TestSanitizeXMLDeclarationIsReadAsHTML(t *testing.T) {
	expectSanitized(t, SanitizeHTML(" <?xml version=\"1.0\"?><p>a<div>b</div>"), " <p>a</p><div>b</div>")
}

func TestSanitizeTheTestPagesKeepTheirText(t *testing.T) {
	for _, f := range markdownFixtures {
		doc := ParseWithURL(readFixture(t, f[0]+".html"), f[1])
		sanitized := doc.Sanitize()

		// what a browser shows of the page is still there; only the text of buttons and other forms controls is not
		before := doc.Find(By(TagBody)).Text()
		after := HTMLToText(sanitized)
		if float64(len(after)) < float64(len(before))*0.8 {
			t.Errorf("%s: %d bytes of text, %d before", f[0], len(after), len(before))
		}
		checkSanitized(t, sanitized, f[0])
		if again := SanitizeHTML(sanitized); again != sanitized {
			t.Errorf("%s: not stable:\n%s", f[0], firstDifference(again, sanitized))
		}
	}
}

// ----- random markup -----

var sanitizePieces = []string{
	"<p>", "</p>", "<div class=\"a\">", "</div>", "<b>", "</b>", "<i>", "</i>", "<a href=\"/x\">", "<a href=\"javascript:alert(1)\">",
	"<a href=\"jav&#x09;ascript:1\">", "<a href=\"  JAVASCRIPT:1\">", "</a>", "<img src=x onerror=alert(1)>", "<img src=\"data:text/html,x\">",
	"<script>alert(1)</script>", "<script>", "</script>", "<style>b{}</style>", "<svg><a href=javascript:1>s</a></svg>",
	"<math><mi>x</mi><style><img src=x onerror=1></style></math>", "<table>", "<tr>", "<td>", "</td>", "</table>",
	"<ul>", "<li>", "</ul>", "<!--", "-->", "<!-- c -->", "<![CDATA[", "]]>", "<noscript>", "</noscript>", "<template>",
	"</template>", "<textarea>", "</textarea>", "<title>", "</title>", "<xmp>", "</xmp>", "<iframe src=x>", "</iframe>",
	"<form>", "<input value=\"x\">", "<select><option>o</select>", "<p title=\"", "\">", "'", "\"", "<", ">", "&",
	"&lt;", "&gt;", "&amp;", "&quot;", "&#60;", "&#x3c;", "text", " ", "\n", "<span style=\"color:red;background:url(x)\">",
	"<span style=\"x:expression(1)\">", "</span>", "<p onclick=\"x\">", "<div/>", "<br/>", "<x-y>", "</x-y>", "<!doctype html>",
	"<base href=x>", "<meta charset=x>", "<plaintext>", "<object data=x>", "</object>", "<a href=\"&#106;avascript:1\">",
	"<img srcset=\"a 1x, javascript:1 2x\">", "<p/onclick=1>", "<img/src=x/onerror=1>", "<a href=x id=a id=b ID=c>",
	"<IMG SRC=x ONERROR=1>", "</", "<!", "<?xml x?>", "<h1>", "</h1>", "<blockquote>", "</blockquote>", "<code>", "</code>",
}

// The .NET version parses the result with AngleSharp, as a browser would; here the result is read by this parser,
// which records the same tags in markup the sanitizer wrote (lower-case names, quoted values, every element closed).
func TestSanitizeRandomMarkupKeepsOnlyWhatIsAllowedAndASecondPassChangesNothing(t *testing.T) {
	cases := 3000
	if testing.Short() {
		cases = 500
	}
	random := rand.New(rand.NewSource(20261122))
	var html strings.Builder
	for n := 0; n < cases; n++ {
		html.Reset()
		count := 1 + random.Intn(24)
		for k := 0; k < count; k++ {
			html.WriteString(sanitizePieces[random.Intn(len(sanitizePieces))])
		}
		input := html.String()
		once := SanitizeHTML(input)
		checkSanitized(t, once, input)
		if twice := SanitizeHTML(once); twice != once {
			t.Fatalf("not stable: %q\n%s", input, firstDifference(twice, once))
		}
	}
}

// checkSanitized: the sanitized markup has only allowed tags and attributes, and no script URL or CSS.
func checkSanitized(t *testing.T, sanitized, input string) {
	t.Helper()
	tags := NewStringSet(defaultSanitizeTags...)
	attributes := NewStringSet(defaultSanitizeAttributes...)
	doc := Parse(sanitized)
	for i := 0; i < doc.Len(); i++ {
		n := doc.Node(i)
		if !tags.Contains(n.Name()) {
			t.Fatalf("<%s> from: %q\n=> %q", n.Name(), input, sanitized)
		}
		for _, a := range n.Attributes() {
			name := a.Name
			if !attributes.Contains(name) || strings.HasPrefix(strings.ToLower(name), "on") {
				t.Fatalf("%s on <%s> from: %q", name, n.Name(), input)
			}
			value := a.Body()
			switch name {
			case "href", "src", "cite", "srcset":
				compact := strings.ToLower(strings.Map(func(r rune) rune {
					if r <= ' ' {
						return -1
					}
					return r
				}, value))
				if strings.Contains(compact, "javascript:") || strings.Contains(compact, "vbscript:") || strings.HasPrefix(compact, "data:") {
					t.Fatalf("%s=%q from: %q", name, value, input)
				}
			case "style":
				v := strings.ToLower(value)
				if strings.Contains(v, "url") || strings.Contains(v, "expression") || strings.Contains(v, "\\") {
					t.Fatalf("style=%q from: %q", value, input)
				}
			}
		}
	}
}

// ----- hostile markup: linear time -----

const sanitizeMany = 100_000

// Before 1.8.1 the .NET sanitizer looked through all the open elements at every block (6 s for 100,000 nested
// divs, 1 MB); the scan for the element a tag ends is bounded.
var hostileSanitize = map[string]func() string{
	"deep divs": func() string {
		return strings.Repeat("<div>", sanitizeMany) + "text, with commas" + strings.Repeat("</div>", sanitizeMany)
	},
	"deep divs with line breaks": func() string {
		return strings.Repeat("<div>x<br>", sanitizeMany/4) + strings.Repeat("</div>", sanitizeMany/4)
	},
	"deep headings": func() string {
		return "<title>A title of the page here</title>" + strings.Repeat("<h2>", sanitizeMany) + "x" + strings.Repeat("</h2>", sanitizeMany)
	},
	"deep bylines": func() string {
		return strings.Repeat("<div class=\"author\">", sanitizeMany) + "x" + strings.Repeat("</div>", sanitizeMany)
	},
	"deep articles": func() string {
		return strings.Repeat("<article>", sanitizeMany/4) + strings.Repeat("text of an article, long enough to count. ", 10) + strings.Repeat("</article>", sanitizeMany/4)
	},
	"deep spans":          func() string { return strings.Repeat("<span>", sanitizeMany) + "x" },
	"unclosed paragraphs": func() string { return strings.Repeat("<p>a", sanitizeMany) },
	"unclosed list items": func() string { return "<ul>" + strings.Repeat("<li>a", sanitizeMany) },
	"unclosed cells":      func() string { return strings.Repeat("<table><tr><td>a", sanitizeMany/4) },
	"cells out of tables": func() string { return strings.Repeat("<p><td><div>a", sanitizeMany/4) },
	"unclosed fonts":      func() string { return strings.Repeat("<font>", sanitizeMany) + strings.Repeat("<p>a", sanitizeMany) },
	"many paragraphs": func() string {
		return "<div>" + strings.Repeat("<div class=\"x\"><p>Some text, with commas, long enough to count as a paragraph.</p></div>", sanitizeMany/4) + "</div>"
	},
}

func TestSanitizeHostileMarkupTakesLinearTime(t *testing.T) {
	for name, build := range hostileSanitize {
		doc := Parse("<html><body>" + build() + "</body></html>")

		// Milliseconds when linear, well under the limit on a slow CI runner; the test does not wait for a quadratic run.
		done := make(chan string, 1)
		go func() { done <- doc.Sanitize() }()
		var sanitized string
		select {
		case sanitized = <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("not done in 10 s: %s", name)
		}
		if again := SanitizeHTML(sanitized); again != sanitized {
			t.Errorf("%s: not stable:\n%s", name, firstDifference(again, sanitized))
		}
	}
}
