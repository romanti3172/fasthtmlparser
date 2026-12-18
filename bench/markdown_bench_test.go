package bench

import (
	"strings"
	"testing"

	htmltomarkdown "github.com/JohannesKaufmann/html-to-markdown/v2"
	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	fh "github.com/romanti3172/fasthtmlparser"
)

// HTML → Markdown of a whole page, parsing included, with absolute links (the page URL), against
// github.com/JohannesKaufmann/html-to-markdown v2, the most used HTML → Markdown library of Go.
//
//	cd bench && go test -run '^$' -bench Markdown -benchmem

const pageURL = "https://books.toscrape.com/"

func markdownFast(page string) string { return fh.ParseWithURL(page, pageURL).Markdown() }

func markdownHTMLToMarkdown(page string) string {
	md, err := htmltomarkdown.ConvertString(page, converter.WithDomain(pageURL))
	if err != nil {
		panic(err)
	}
	return md
}

// TestSameMarkdownContent checks that both libraries give the books and their links (the Markdown itself differs
// in details: escaping, list markers, blank lines).
func TestSameMarkdownContent(t *testing.T) {
	for name, convert := range map[string]func(string) string{"fasthtmlparser": markdownFast, "html-to-markdown": markdownHTMLToMarkdown} {
		md := convert(books)
		for _, want := range []string{"A Light in the ...", "https://books.toscrape.com/catalogue/a-light-in-the-attic_1000/index.html", "£51.77"} {
			if !strings.Contains(md, want) {
				t.Errorf("%s: no %q in the Markdown", name, want)
			}
		}
	}
}

func BenchmarkMarkdown(b *testing.B) {
	for _, p := range pages[:4] {
		b.Run(p.name+"/fasthtmlparser", func(b *testing.B) {
			b.SetBytes(int64(len(p.html)))
			for b.Loop() {
				markdownFast(p.html)
			}
		})
		b.Run(p.name+"/html-to-markdown", func(b *testing.B) {
			b.SetBytes(int64(len(p.html)))
			for b.Loop() {
				markdownHTMLToMarkdown(p.html)
			}
		})
	}
}
