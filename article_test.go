package fasthtmlparser

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Article(): the main content of a page and its metadata, as Mozilla's Readability finds them (ArticleTests.cs,
// ArticleAndSanitizerHardeningTests.cs, SanitizerAndReadabilityPackageTests.cs).

const articleParagraph = "The quick brown fox jumps over the lazy dog, again and again, while the reporters watch, take notes, and ask " +
	"whether the dog will ever wake up, which, as everyone knows, it never does before noon."

func articlePage(head, body string) string {
	return `<!doctype html><html lang="en"><head><meta charset="utf-8">` + head + "</head><body>" + body + "</body></html>"
}

var newsBody = `<nav class="menu"><ul><li><a href="/">Home</a></li><li><a href="/news">News</a></li><li><a href="/sport">Sport</a></li></ul></nav>` +
	`<div class="sidebar"><h3>Popular</h3><ul><li><a href="/a">Another story people read</a></li><li><a href="/b">And one more story</a></li></ul></div>` +
	`<div id="main"><article class="post">` +
	`<h1>Foxes and dogs: a story of a long morning</h1>` +
	`<p class="byline">By <a rel="author" href="/authors/jane">Jane Doe</a></p>` +
	"<p>" + articleParagraph + "</p>" +
	`<p style="color:red" onclick="track()">A second paragraph, with <a href="/more">a link</a> and <b>bold</b> text, ` +
	`long enough to count as a paragraph of the story and not as a caption, as the rules say.</p>` +
	`<img data-src="/img/fox.jpg" src="data:image/gif;base64,R0lGODlhAQABAAAAACw=" alt="A fox">` +
	`<script>var tracking = 1;</script>` +
	"<p>" + articleParagraph + " " + articleParagraph + "</p>" +
	`<div class="share-buttons"><a href="https://twitter.com/share">Tweet</a> <a href="https://facebook.com/share">Share</a></div>` +
	`<p hidden>A hidden paragraph that a reader does not see, so it is not a part of the article that is shown.</p>` +
	`</article></div>` +
	`<div id="comments"><h3>Comments</h3><p>First! What a great story about a fox, I loved every word of it, really.</p></div>` +
	`<footer class="footer"><p>Copyright 2026 Example News. All rights reserved. Terms of use and privacy policy.</p></footer>`

func mustArticle(t *testing.T, a *Article) *Article {
	t.Helper()
	if a == nil {
		t.Fatal("no article")
	}
	return a
}

func expectEqual(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %q, want %q", what, got, want)
	}
}

func TestArticleIsTheStoryWithoutTheRestOfThePage(t *testing.T) {
	a := mustArticle(t, ParseWithURL(articlePage("<title>Foxes and dogs: a story of a long morning | Example News</title>", newsBody),
		"https://news.example.com/2026/11/foxes").Article())

	text := a.TextContent()
	for _, want := range []string{"The quick brown fox jumps over the lazy dog", "A second paragraph"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q not in %q", want, text)
		}
	}
	for _, not := range []string{"Home", "Popular", "First!", "Copyright", "tracking", "hidden paragraph", "Tweet"} {
		if strings.Contains(text, not) {
			t.Errorf("%q in %q", not, text)
		}
	}

	// clean HTML: no scripts, handlers, styles, classes; the links and the lazy image absolute
	if regexp.MustCompile(`(?i)onclick|style=|class=|<script`).MatchString(a.Content) {
		t.Error(a.Content)
	}
	for _, want := range []string{`<a href="https://news.example.com/more">a link</a>`, `<img src="https://news.example.com/img/fox.jpg" alt="A fox">`} {
		if !strings.Contains(a.Content, want) {
			t.Errorf("%q not in %q", want, a.Content)
		}
	}
	for _, want := range []string{"[a link](https://news.example.com/more)", "![A fox](https://news.example.com/img/fox.jpg)"} {
		if !strings.Contains(a.Markdown(), want) {
			t.Errorf("%q not in %q", want, a.Markdown())
		}
	}

	expectEqual(t, "title", a.Title, "Foxes and dogs: a story of a long morning")
	expectEqual(t, "byline", a.Byline, "By Jane Doe") // the text of the byline element, as Readability takes it
	expectEqual(t, "language", a.Language, "en")
	if a.Length() != utf16Len(a.TextContent()) {
		t.Error("length", a.Length())
	}
	if !strings.HasPrefix(a.Excerpt, "The quick brown fox") {
		t.Error("excerpt", a.Excerpt)
	}
}

func TestArticleMetadataFromJSONLDComesFirst(t *testing.T) {
	const jsonLD = `<script type="application/ld+json">{"@context":"https://schema.org","@graph":[{"@type":"WebSite","name":"Site"},` +
		`{"@type":"NewsArticle","headline":"Foxes and dogs","author":[{"@type":"Person","name":"Jane Doe"},{"name":"John Roe"}],` +
		`"datePublished":"2026-11-20T08:00:00Z","description":"What the fox did.","publisher":{"name":"Example News"},` +
		`"image":{"@type":"ImageObject","url":"/img/lead.jpg"}}]}</script>`
	const meta = `<meta property="og:title" content="OG title"><meta property="og:site_name" content="OG site">` +
		`<meta name="author" content="Meta Author"><meta property="og:image" content="https://cdn.example.com/og.jpg">`

	a := mustArticle(t, ReadArticle(articlePage("<title>Page title</title>"+jsonLD+meta, newsBody), "https://news.example.com/2026/11/foxes"))
	expectEqual(t, "title", a.Title, "Foxes and dogs")
	expectEqual(t, "byline", a.Byline, "Jane Doe, John Roe")
	expectEqual(t, "excerpt", a.Excerpt, "What the fox did.")
	expectEqual(t, "siteName", a.SiteName, "Example News")
	expectEqual(t, "publishedTime", a.PublishedTime, "2026-11-20T08:00:00Z")
	expectEqual(t, "image", a.Image, "https://news.example.com/img/lead.jpg")
}

func TestArticleMetadataFromJSONLDReferencesLeaveItToTheMetaTags(t *testing.T) {
	// Yoast gives the author, the publisher and the image as {"@id"} references into the graph. They are not
	// followed, as in Readability: og:site_name and og:image win.
	const jsonLD = `<script type="application/ld+json">{"@context":"https://schema.org","@graph":[` +
		`{"@type":"Article","@id":"https://news.example.com/foxes/#article","headline":"Foxes and dogs",` +
		`"author":{"@id":"https://news.example.com/#/schema/person/jane"},"publisher":{"@id":"https://news.example.com/#organization"},` +
		`"image":{"@id":"https://news.example.com/foxes/#primaryimage"},"datePublished":"2026-11-20T08:00:00+00:00"},` +
		`{"@type":"ImageObject","@id":"https://news.example.com/foxes/#primaryimage","url":"https://news.example.com/img/lead.jpg"},` +
		`{"@type":"Organization","@id":"https://news.example.com/#organization","name":"Example News"},` +
		`{"@type":"Person","@id":"https://news.example.com/#/schema/person/jane","name":"Jane Doe"}]}</script>`
	const meta = `<meta property="og:site_name" content="OG site"><meta property="og:image" content="https://cdn.example.com/og.jpg">`

	a := mustArticle(t, ReadArticle(articlePage("<title>Page title</title>"+jsonLD+meta, newsBody), "https://news.example.com/foxes/"))
	expectEqual(t, "title", a.Title, "Foxes and dogs")
	expectEqual(t, "publishedTime", a.PublishedTime, "2026-11-20T08:00:00+00:00")
	expectEqual(t, "siteName", a.SiteName, "OG site")
	expectEqual(t, "image", a.Image, "https://cdn.example.com/og.jpg")
}

func TestArticleMetadataFromJSONLDAsSitesWriteIt(t *testing.T) {
	// a raw line break in a string and a trailing semicolon: not JSON, read anyway
	const jsonLD = "<script type=\"application/ld+json\">\n{\"@type\":\"NewsArticle\",\"headline\":\"Foxes and dogs\"," +
		"\"description\":\"What the fox\ndid.\",\"author\":\"Jane Doe\"};\n</script>"
	a := mustArticle(t, ReadArticle(articlePage("<title>Page title</title>"+jsonLD, newsBody), "https://news.example.com/x"))
	expectEqual(t, "title", a.Title, "Foxes and dogs")
	expectEqual(t, "excerpt", a.Excerpt, "What the fox did.")
	expectEqual(t, "byline", a.Byline, "Jane Doe")
}

func TestArticleImageIsTheImageNotItsTypeOrSize(t *testing.T) {
	// og:image:type came after og:image and took its place: "image/jpeg" as the address of the image
	const meta = `<meta property="og:image" content="https://cdn.example.com/lead.webp">` +
		`<meta property="og:image:width" content="1920"><meta property="og:image:type" content="image/jpeg">` +
		`<meta property="og:title:alt" content="not the title"><meta property="og:title" content="The title">`
	a := mustArticle(t, ReadArticle(articlePage(meta, newsBody), "https://news.example.com/x"))
	expectEqual(t, "image", a.Image, "https://cdn.example.com/lead.webp")
	expectEqual(t, "title", a.Title, "The title")
}

func TestArticleImageIsAWebAddressOnly(t *testing.T) {
	for _, image := range []string{"javascript:alert(1)", "data:image/svg+xml,<svg onload=alert(1)>", "vbscript:x"} {
		meta := `<meta property="og:image" content="` + image + `">`
		expectEqual(t, image, mustArticle(t, ReadArticle(articlePage(meta, newsBody), "https://news.example.com/x")).Image, "")
		expectEqual(t, image, mustArticle(t, ReadArticle(articlePage(meta, newsBody), "")).Image, "")
	}
	expectEqual(t, "relative", mustArticle(t, ReadArticle(articlePage(`<meta property="og:image" content="/img/a.png">`, newsBody), "")).Image, "/img/a.png")
}

func TestArticleMetadataFromMetaTagsWhenThereIsNoJSONLD(t *testing.T) {
	const meta = `<meta property="og:title" content="The &amp; title"><meta property="og:site_name" content="Example News">` +
		`<meta name="author" content="Meta Author"><meta property="article:published_time" content="2026-11-21">` +
		`<meta name="description" content="A description."><meta name="twitter:image" content="/t.jpg">` +
		`<script type="application/ld+json">{ broken json</script>`
	a := mustArticle(t, ReadArticle(articlePage("<title>Page title</title>"+meta, newsBody), "https://news.example.com/x"))
	expectEqual(t, "title", a.Title, "The & title")
	expectEqual(t, "byline", a.Byline, "Meta Author")
	expectEqual(t, "excerpt", a.Excerpt, "A description.")
	expectEqual(t, "siteName", a.SiteName, "Example News")
	expectEqual(t, "publishedTime", a.PublishedTime, "2026-11-21")
	expectEqual(t, "image", a.Image, "https://news.example.com/t.jpg")
}

func TestArticleTitleWithoutTheSiteName(t *testing.T) {
	for _, c := range [][2]string{
		{"A long article title about foxes | Example News", "A long article title about foxes"},
		{"Example News - A long article title about foxes and dogs", "A long article title about foxes and dogs"},
		{"Example News: A long article title about foxes", "A long article title about foxes"},
		{"Short | Site", "Short | Site"},
	} {
		a := mustArticle(t, Parse(articlePage("<title>"+c[0]+"</title>", "<div><p>"+articleParagraph+"</p><p>"+articleParagraph+"</p></div>")).Article())
		expectEqual(t, c[0], a.Title, c[1])
	}
}

func TestArticlePageWithoutTextHasNoArticle(t *testing.T) {
	var nilDoc *Document
	for _, a := range []*Article{Parse("").Article(), Parse("<html><body><script>x()</script><img src=a.png></body></html>").Article(),
		nilDoc.Article(), ReadArticle("", "")} {
		if a != nil {
			t.Errorf("an article: %q", a.Content)
		}
	}
}

func TestArticleShortPageStillGivesItsText(t *testing.T) {
	// less than 500 chars: Readability tries again with fewer rules and takes the longest result
	a := mustArticle(t, Parse(articlePage("<title>Note</title>", `<div class="comment"><p>Only a short note here, in a part named comment.</p></div>`)).Article())
	expectEqual(t, "text", a.TextContent(), "Only a short note here, in a part named comment.")
}

func TestArticleDataTablesAreKeptLayoutListsOfLinksAreNot(t *testing.T) {
	var rows strings.Builder
	for i := 1; i <= 12; i++ {
		fmt.Fprintf(&rows, "<tr><td>Fox %d</td><td>%d kg</td><td>Forest</td></tr>", i, i*3)
	}
	body := `<div class="content"><p>` + articleParagraph + `</p><table><tr><th>Name</th><th>Weight</th><th>Home</th></tr>` + rows.String() + `</table>` +
		`<p>` + articleParagraph + `</p><ul class="related"><li><a href="/1">Related one</a></li><li><a href="/2">Related two</a></li></ul></div>`
	a := mustArticle(t, Parse(articlePage("<title>Foxes by weight in a forest near us</title>", body)).Article())
	if !strings.Contains(a.Content, "<th>Weight</th>") {
		t.Error(a.Content)
	}
	if !strings.Contains(a.Markdown(), "| Fox 12 | 36 kg | Forest |") {
		t.Error(a.Markdown())
	}
	if strings.Contains(a.TextContent(), "Related one") {
		t.Error(a.Content)
	}
}

func TestIsProbablyReadableForAnArticleNotForAListOfLinks(t *testing.T) {
	if !Parse(articlePage("", newsBody)).IsProbablyReadable() || !Parse(articlePage("", newsBody)).IsProbablyReadableWith(100, 5) {
		t.Error("the news page is not readable")
	}
	var links strings.Builder
	for i := 1; i <= 50; i++ {
		fmt.Fprintf(&links, `<li><a href="/%d">Story number %d</a></li>`, i, i)
	}
	var nilDoc *Document
	if Parse(articlePage("", "<ul>"+links.String()+"</ul>")).IsProbablyReadable() ||
		Parse(articlePage("", "<p hidden>"+strings.Repeat(articleParagraph, 3)+"</p>")).IsProbablyReadable() ||
		nilDoc.IsProbablyReadable() || IsProbablyReadableHTML("") {
		t.Error("readable")
	}
}

func TestReadArticleIsTheArticleOfTheParsedPage(t *testing.T) {
	const html = `<html><head><title>A title of the story about foxes</title></head><body><nav><a href=/>Home</a></nav>` +
		`<article><p>The quick brown fox jumps over the lazy dog, again and again, while the reporters watch, take notes, and ask.</p>` +
		`<p>A second paragraph, long enough to count as one, with <a href="/more">a link</a> in it, as the rules say.</p></article></body></html>`
	a := mustArticle(t, ReadArticle(html, "https://example.com/news/1"))
	want := mustArticle(t, ParseWithURL(html, "https://example.com/news/1").Article())
	expectEqual(t, "content", a.Content, want.Content)
	expectEqual(t, "title", a.Title, want.Title)
	if !strings.Contains(a.Markdown(), "[a link](https://example.com/more)") {
		t.Error(a.Markdown())
	}
	if IsProbablyReadableHTML(html) || !Parse(html).IsProbablyReadableWith(50, 5) {
		t.Error("readable")
	}
}

// The pages of this repository give an article or nothing, and never panic.
func TestArticleOfEveryTestPage(t *testing.T) {
	files, _ := filepath.Glob("testdata/*/input/*.html")
	more, _ := filepath.Glob("bench/testdata/*.html")
	for _, file := range append(files, more...) {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		a := ParseWithURL(string(source), "https://example.com/page").Article()
		if a == nil {
			continue
		}
		if a.Length() <= 0 {
			t.Error(file, "empty article")
		}
		_ = a.Markdown()
	}
}

// Sanitize, Article and IsProbablyReadable on hostile markup: linear time, nothing panics.
func TestArticleHostileMarkupInLinearTime(t *testing.T) {
	const many = 100_000
	hostile := map[string]string{
		"deep divs":                  strings.Repeat("<div>", many) + "text, with commas" + strings.Repeat("</div>", many),
		"deep divs with line breaks": strings.Repeat("<div>x<br>", many/4) + strings.Repeat("</div>", many/4),
		"deep headings":              "<title>A title of the page here</title>" + strings.Repeat("<h2>", many) + "x" + strings.Repeat("</h2>", many),
		"deep bylines":               strings.Repeat(`<div class="author">`, many) + "x" + strings.Repeat("</div>", many),
		"deep articles":              strings.Repeat("<article>", many/4) + strings.Repeat("text of an article, long enough to count. ", 10) + strings.Repeat("</article>", many/4),
		"deep spans":                 strings.Repeat("<span>", many) + "x",
		"unclosed paragraphs":        strings.Repeat("<p>a", many),
		"unclosed list items":        "<ul>" + strings.Repeat("<li>a", many),
		"unclosed cells":             strings.Repeat("<table><tr><td>a", many/4),
		"cells out of tables":        strings.Repeat("<p><td><div>a", many/4),
		"many paragraphs":            "<div>" + strings.Repeat(`<div class="x"><p>Some text, with commas, long enough to count as a paragraph.</p></div>`, many/4) + "</div>",
	}
	for name, body := range hostile {
		doc := Parse("<html><body>" + body + "</body></html>")
		done := make(chan string, 1)
		go func() {
			sanitized := doc.Sanitize()
			doc.Article()
			doc.IsProbablyReadable()
			done <- sanitized
		}()
		select {
		case sanitized := <-done:
			if again := SanitizeHTML(sanitized); again != sanitized {
				t.Errorf("%s: sanitizing again changes the result", name)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("not done in 10 s: %s", name)
		}
	}
}
