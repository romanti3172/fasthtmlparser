package bench

import (
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"unicode"

	readability "github.com/go-shiori/go-readability"
	fh "github.com/romanti3172/fasthtmlparser"
)

// The article of a page: from the HTML string to its title, metadata and text, against go-shiori/go-readability
// (Readability.js ported to Go on x/net/html). The repository has no article pages; the test pages of Mozilla
// Readability are used, as ArticleBenchmarks of the .NET version does: clone github.com/mozilla/readability and set
// FHP_READABILITY_PAGES to its test/test-pages folder. Without it only the repository's pages are run.
//
//	cd bench && FHP_READABILITY_PAGES=<dir> go test -run '^$' -bench Article -benchmem
//	cd bench && FHP_READABILITY_PAGES=<dir> go test -run ArticleQuality -v   // text F1 against Readability.js

const articleURL = "http://fakehost/test/page.html"

// the pages of the .NET benchmarks
var mozillaBenchPages = []struct{ name, dir string }{
	{"ars_56KB", "ars-1"}, {"medium_120KB", "medium-1"}, {"wikipedia_244KB", "wikipedia"},
	{"nytimes_309KB", "nytimes-1"}, {"guardian_1.1MB", "guardian-1"},
}

func articlePages() []struct{ name, html string } {
	list := []struct{ name, html string }{{"laptops_38KB", laptops}, {"books_51KB", books}}
	if root := os.Getenv("FHP_READABILITY_PAGES"); root != "" {
		for _, p := range mozillaBenchPages {
			data, err := os.ReadFile(filepath.Join(root, p.dir, "source.html"))
			if err != nil {
				panic(err)
			}
			list = append(list, struct{ name, html string }{p.name, string(data)})
		}
	}
	return list
}

var articleBase, _ = url.Parse(articleURL)

func articleFast(page string) (title, text string) {
	a := fh.ReadArticle(page, articleURL)
	if a == nil {
		return "", ""
	}
	return a.Title, a.TextContent()
}

func articleShiori(page string) (title, text string) {
	a, err := readability.FromReader(strings.NewReader(page), articleBase)
	if err != nil {
		return "", ""
	}
	return a.Title, a.TextContent
}

func BenchmarkArticle(b *testing.B) {
	for _, p := range articlePages() {
		b.Run(p.name+"/fasthtmlparser", func(b *testing.B) {
			b.SetBytes(int64(len(p.html)))
			for b.Loop() {
				articleFast(p.html)
			}
		})
		b.Run(p.name+"/go-readability", func(b *testing.B) {
			b.SetBytes(int64(len(p.html)))
			for b.Loop() {
				articleShiori(p.html)
			}
		})
	}
}

// TestArticleQuality compares the text of the article of each Mozilla test page with the one Readability.js gives
// (expected.html), word by word (F1), for both libraries: a faster result is no better if it is another text.
func TestArticleQuality(t *testing.T) {
	root := os.Getenv("FHP_READABILITY_PAGES")
	if root == "" {
		t.Skip("FHP_READABILITY_PAGES is not set")
	}
	dirs, _ := filepath.Glob(filepath.Join(root, "*"))
	sort.Strings(dirs)
	var fast, shiori float64
	pages := 0
	for _, dir := range dirs {
		source, err1 := os.ReadFile(filepath.Join(dir, "source.html"))
		expected, err2 := os.ReadFile(filepath.Join(dir, "expected.html"))
		if err1 != nil || err2 != nil {
			continue
		}
		want := fh.HTMLToText(string(expected))
		_, a := articleFast(string(source))
		_, s := articleShiori(string(source))
		fast += wordF1(a, want)
		shiori += wordF1(s, want)
		pages++
	}
	t.Logf("%d pages, mean F1 of the text against Readability.js: fasthtmlparser %.3f, go-readability %.3f", pages, fast/float64(pages), shiori/float64(pages))
	if pages > 0 && fast/float64(pages) < 0.98 {
		t.Errorf("mean F1 %.3f", fast/float64(pages))
	}
}

var notWord = regexp.MustCompile(`[^\pL\pN_]+`)

func wordF1(actual, expected string) float64 {
	words := func(s string) []string {
		var w []string
		for _, x := range notWord.Split(strings.Map(unicode.ToLower, s), -1) {
			if x != "" {
				w = append(w, x)
			}
		}
		return w
	}
	a, e := words(actual), words(expected)
	if len(a) == 0 && len(e) == 0 {
		return 1
	}
	bag := map[string]int{}
	for _, w := range e {
		bag[w]++
	}
	common := 0
	for _, w := range a {
		if bag[w] > 0 {
			bag[w]--
			common++
		}
	}
	if common == 0 {
		return 0
	}
	p, r := float64(common)/float64(len(a)), float64(common)/float64(len(e))
	return math.Round(2*p*r/(p+r)*1e6) / 1e6
}
