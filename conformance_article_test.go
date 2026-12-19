package fasthtmlparser

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Article and IsProbablyReadable compared with what z3l.FastHtmlParser (.NET) makes of the same pages, every field
// byte for byte: "probablyReadable" and "article" of the feature data (tools/conformance/README.md, Features.cs) on
// both sets of pages, and Article() of the 130 test pages of Mozilla Readability (testdata/features/expected-
// articles; the pages are not in this repository: clone github.com/mozilla/readability and set
// FHP_READABILITY_PAGES to its test/test-pages folder).

type articleDump struct {
	Title         *string `json:"title"`
	Byline        *string `json:"byline"`
	Excerpt       *string `json:"excerpt"`
	SiteName      *string `json:"siteName"`
	PublishedTime *string `json:"publishedTime"`
	Image         *string `json:"image"`
	Language      *string `json:"language"`
	Content       string  `json:"content"`
	TextContent   string  `json:"textContent"`
	Length        int     `json:"length"`
}

type articleData struct {
	ProbablyReadable bool         `json:"probablyReadable"`
	Article          *articleDump `json:"article"`
}

// compareArticle returns what differs; "" when nothing does.
func compareArticle(doc *Document, want articleData) string {
	var problems []string
	if got := doc.IsProbablyReadable(); got != want.ProbablyReadable {
		problems = append(problems, fmt.Sprintf("probablyReadable: go %v, .net %v", got, want.ProbablyReadable))
	}
	got := doc.Article()
	switch {
	case got == nil && want.Article == nil:
		return strings.Join(problems, "\n")
	case got == nil || want.Article == nil:
		problems = append(problems, fmt.Sprintf("article: go %v, .net %v", got != nil, want.Article != nil))
		return strings.Join(problems, "\n")
	}
	w := want.Article
	field := func(name, g string, w *string) {
		ws := ""
		if w != nil {
			ws = *w
		}
		if g != ws {
			problems = append(problems, fmt.Sprintf("%s:\n  go:   %q\n  .net: %q", name, clipText(g), clipText(ws)))
		}
	}
	field("title", got.Title, w.Title)
	field("byline", got.Byline, w.Byline)
	field("excerpt", got.Excerpt, w.Excerpt)
	field("siteName", got.SiteName, w.SiteName)
	field("publishedTime", got.PublishedTime, w.PublishedTime)
	field("image", got.Image, w.Image)
	field("language", got.Language, w.Language)
	field("content", got.Content, &w.Content)
	text := got.TextContent()
	field("textContent", text, &w.TextContent)
	// The .NET data is made on Windows, where TextContent breaks lines with "\r\n" (Environment.NewLine) and Length
	// counts both chars; Go's TextContent breaks them with "\n".
	if length := got.Length() + strings.Count(text, "\n"); length != w.Length {
		problems = append(problems, fmt.Sprintf("length: go %d, .net %d", length, w.Length))
	}
	return strings.Join(problems, "\n")
}

func clipText(s string) string {
	if len(s) > 600 {
		return s[:600] + "..."
	}
	return s
}

func TestFeatureConformanceArticle(t *testing.T) {
	pages, articles, readable, mismatches := 0, 0, 0, 0
	for _, set := range featureSets {
		expected, err := filepath.Glob(filepath.Join(set[1], "*.json"))
		if err != nil || len(expected) == 0 {
			t.Fatal("no expected data in", set[1], err)
		}
		for _, file := range expected {
			name := strings.TrimSuffix(filepath.Base(file), ".json")
			source, err := os.ReadFile(filepath.Join(set[0], name+".html"))
			if err != nil {
				t.Fatal(err)
			}
			var want articleData
			if data, err := os.ReadFile(file); err != nil || json.Unmarshal(data, &want) != nil {
				t.Fatal(file, err)
			}
			pages++
			if want.Article != nil {
				articles++
			}
			if want.ProbablyReadable {
				readable++
			}
			if problem := compareArticle(ParseWithURL(string(source), conformancePageURL), want); problem != "" {
				mismatches++
				t.Errorf("%s:\n%s", file, problem)
			}
		}
	}
	t.Logf("%d pages (%d with an article, %d probably readable); %d pages differ", pages, articles, readable, mismatches)
}

// mozillaArticleURL is the page URL of Readability's own tests.
const mozillaArticleURL = "http://fakehost/test/page.html"

func TestMozillaReadabilityPages(t *testing.T) {
	root := os.Getenv("FHP_READABILITY_PAGES")
	if root == "" {
		t.Skip("FHP_READABILITY_PAGES is not set: clone github.com/mozilla/readability and point it at test/test-pages")
	}
	expected, err := filepath.Glob("testdata/features/expected-articles/*.json")
	if err != nil || len(expected) == 0 {
		t.Fatal("no expected articles", err)
	}
	pages, mismatches := 0, 0
	for _, file := range expected {
		name := strings.TrimSuffix(filepath.Base(file), ".json")
		source, err := os.ReadFile(filepath.Join(root, name, "source.html"))
		if err != nil {
			t.Fatal(err)
		}
		var want articleData
		if data, err := os.ReadFile(file); err != nil || json.Unmarshal(data, &want) != nil {
			t.Fatal(file, err)
		}
		pages++
		if problem := compareArticle(ParseWithURL(string(source), mozillaArticleURL), want); problem != "" {
			mismatches++
			t.Errorf("%s:\n%s", name, problem)
		}
	}
	if dirs, _ := filepath.Glob(filepath.Join(root, "*", "source.html")); len(dirs) != pages {
		t.Errorf("%d test pages in %s, %d expected", len(dirs), root, pages)
	}
	t.Logf("%d Mozilla test pages; %d differ", pages, mismatches)
}
