package fasthtmlparser

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Sanitize compared with what z3l.FastHtmlParser (.NET) makes of the same pages, byte for byte: every field of
// "sanitize" in the feature data (tools/conformance/README.md) on both sets of pages, with the option sets of
// tools/conformance/Features.cs.

type sanitizeData struct {
	Sanitize struct {
		Page   string            `json:"page"`
		PageA  string            `json:"pageA"`
		PageB  string            `json:"pageB"`
		Text   *string           `json:"text"`
		Scopes []json.RawMessage `json:"scopes"`
	} `json:"sanitize"`
}

// sanitizeA is SanitizeA() of Features.cs.
func sanitizeA() *SanitizeOptions {
	o := NewSanitizeOptions()
	o.LinkRel = "nofollow noopener"
	o.AllowedAttributes.Remove("style")
	o.AllowedTags.Add("iframe")
	o.RemovedWithContent.Remove("iframe")
	o.AllowedSchemes.Add("ftp")
	o.AllowedCSSProperties.Remove("color")
	return o
}

// sanitizeB is SanitizeB() of Features.cs.
func sanitizeB() *SanitizeOptions {
	o := NewSanitizeOptions()
	o.AllowDataAttributes = true
	o.AllowDataImages = true
	o.AbsoluteURLs = false
	return o
}

func TestFeatureConformanceSanitize(t *testing.T) {
	optionsA, optionsB := sanitizeA(), sanitizeB()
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
			var want sanitizeData
			if err := json.Unmarshal(data, &want); err != nil {
				t.Fatal(file, err)
			}
			s := want.Sanitize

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
			compare("page", doc.Sanitize(), s.Page)
			compare("pageA", doc.SanitizeWith(optionsA), s.PageA)
			compare("pageB", doc.SanitizeWith(optionsB), s.PageB)
			text := ""
			if s.Text != nil {
				text = *s.Text
			}
			compare("text", SanitizeHTML(string(source)), text)

			for _, raw := range s.Scopes {
				var scope []any
				if err := json.Unmarshal(raw, &scope); err != nil || len(scope) != 2 {
					t.Fatal(file, "scope", string(raw), err)
				}
				index := int(scope[0].(float64))
				node := doc.Node(index)
				scopes++
				compare(fmt.Sprintf("scope %d <%s>", index, node.Name()), node.Sanitize(), scope[1].(string))
			}

			if len(problems) > 0 {
				t.Errorf("%s:\n%s", file, strings.Join(problems, "\n"))
			}
		}
	}
	t.Logf("%d pages, %d scopes: %d strings compared, %d differ", pages, scopes, fields, mismatches)
}
