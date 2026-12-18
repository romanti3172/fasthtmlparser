package fasthtmlparser

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Markdown compared with what z3l.FastHtmlParser (.NET) makes of the same pages, byte for byte: every field of
// "markdown" in the feature data (tools/conformance/README.md) on both sets of pages.

type markdownData struct {
	Markdown struct {
		Page                string            `json:"page"`
		PageNoLinksNoImages string            `json:"pageNoLinksNoImages"`
		PageLinksOnly       string            `json:"pageLinksOnly"`
		Text                *string           `json:"text"` // null for an empty page
		Scopes              []json.RawMessage `json:"scopes"`
	} `json:"markdown"`
}

func TestFeatureConformanceMarkdown(t *testing.T) {
	noLinks := MarkdownOptions{NoLinks: true, NoImages: true}
	pages, fields, scopes, mismatches := 0, 0, 0, 0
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
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var want markdownData
			if err := json.Unmarshal(data, &want); err != nil {
				t.Fatal(file, err)
			}
			md := want.Markdown

			doc := ParseWithURL(string(source), conformancePageURL)
			pages++

			var problems []string
			compare := func(field, got, want string) {
				fields++
				if got != want {
					mismatches++
					problems = append(problems, fmt.Sprintf("%s:\n%s", field, firstDifference(got, want)))
				}
			}
			compare("page", doc.Markdown(), md.Page)
			compare("pageNoLinksNoImages", doc.MarkdownWith(noLinks), md.PageNoLinksNoImages)
			compare("pageLinksOnly", doc.MarkdownWith(MarkdownOptions{NoImages: true}), md.PageLinksOnly)
			text := ""
			if md.Text != nil {
				text = *md.Text
			}
			compare("text", HTMLToMarkdown(string(source)), text)

			for _, raw := range md.Scopes {
				var scope []any
				if err := json.Unmarshal(raw, &scope); err != nil || len(scope) != 3 {
					t.Fatal(file, "scope", string(raw), err)
				}
				index := int(scope[0].(float64))
				node := doc.Node(index)
				scopes++
				compare(fmt.Sprintf("scope %d <%s>", index, node.Name()), node.Markdown(), scope[1].(string))
				compare(fmt.Sprintf("scope %d <%s> no links", index, node.Name()), node.MarkdownWith(noLinks), scope[2].(string))
			}

			if len(problems) > 0 {
				t.Errorf("%s:\n%s", file, strings.Join(problems, "\n"))
			}
		}
	}
	t.Logf("%d pages, %d scopes: %d strings compared, %d differ", pages, scopes, fields, mismatches)
}

// firstDifference shows where two texts part.
func firstDifference(got, want string) string {
	i := 0
	for i < len(got) && i < len(want) && got[i] == want[i] {
		i++
	}
	from := max(0, i-80)
	clipAt := func(s string) string {
		return s[min(from, len(s)):min(i+120, len(s))]
	}
	return fmt.Sprintf("  at byte %d (go %d bytes, .net %d bytes)\n  go:   %q\n  .net: %q", i, len(got), len(want), clipAt(got), clipAt(want))
}
