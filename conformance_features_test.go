package fasthtmlparser

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The features built on the parser, compared with what z3l.FastHtmlParser (.NET) makes of the same pages
// (tools/conformance/Features.cs; the format is described in tools/conformance/README.md). Tags are named by
// their index in document order. Two sets of pages: the parser's conformance pages (testdata/conformance/input,
// expected in testdata/features/expected-conformance) and the pages made from the .NET feature tests
// (testdata/features/input, expected in testdata/features/expected).

// featureSets: the input dir and the expected dir of each set.
var featureSets = [][2]string{
	{"testdata/conformance/input", "testdata/features/expected-conformance"},
	{"testdata/features/input", "testdata/features/expected"},
}

// formsData: the fields of a feature dump this port has so far.
type formsData struct {
	Attributes json.RawMessage `json:"attributes"`
	Forms      json.RawMessage `json:"forms"`
	FormOf     json.RawMessage `json:"formOf"`
}

func TestFeatureConformanceAttributesAndForms(t *testing.T) {
	pages, attributes, forms, formOf := 0, 0, 0, 0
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
			var want formsData
			if err := json.Unmarshal(data, &want); err != nil {
				t.Fatal(file, err)
			}

			doc := ParseWithURL(string(source), conformancePageURL)
			got := dumpAttributesAndForms(doc)
			pages++

			var problems []string
			compare := func(field string, got any, want json.RawMessage) int {
				g, w := normalizeJSON(t, got), normalizeJSON(t, want)
				if !reflect.DeepEqual(g, w) {
					problems = append(problems, fmt.Sprintf("%s:\n  go:   %s\n  .net: %s", field, clip(g), clip(w)))
				}
				if list, ok := w.([]any); ok {
					return len(list)
				}
				return 0
			}
			attributes += compare("attributes", got.attributes, want.Attributes)
			forms += compare("forms", got.forms, want.Forms)
			formOf += compare("formOf", got.formOf, want.FormOf)
			if len(problems) > 0 {
				t.Errorf("%s:\n%s", file, strings.Join(problems, "\n"))
			}
		}
	}
	t.Logf("%d pages: %d tags with attributes, %d forms, %d tags with a form", pages, attributes, forms, formOf)
}

type formsDump struct {
	attributes, forms, formOf []any
}

// dumpAttributesAndForms writes what Features.cs writes, in the same shape.
func dumpAttributesAndForms(doc *Document) formsDump {
	d := formsDump{attributes: []any{}, forms: []any{}, formOf: []any{}}
	for i := 0; i < doc.Len(); i++ {
		list := doc.Node(i).Attributes()
		if len(list) == 0 {
			continue
		}
		row := []any{}
		for _, a := range list {
			row = append(row, []any{a.Name, a.Value, a.Body(), a.HasValue()})
		}
		d.attributes = append(d.attributes, []any{i, row})
	}

	fields := func(fs Fields) []any {
		list := []any{}
		for _, f := range fs {
			list = append(list, []any{f.Name, f.Value})
		}
		return list
	}
	for _, form := range doc.Forms() {
		controls := []any{}
		bySubmitter := []any{}
		for _, c := range form.Controls() {
			controls = append(controls, c.Index())
			bySubmitter = append(bySubmitter, []any{c.Index(), fields(form.Fields(c))})
		}
		d.forms = append(d.forms, map[string]any{
			"tag":               form.Node().Index(),
			"action":            form.Action(),
			"method":            form.Method(),
			"enctype":           form.Enctype(),
			"controls":          controls,
			"fields":            fields(form.Fields(nil)),
			"fieldsBySubmitter": bySubmitter,
		})
	}

	for i := 0; i < doc.Len(); i++ {
		if f := doc.Node(i).Form(); f != nil {
			d.formOf = append(d.formOf, []any{i, f.Node().Index()})
		}
	}
	return d
}

// normalizeJSON turns a value or raw JSON into the generic form encoding/json reads, for reflect.DeepEqual.
func normalizeJSON(t *testing.T, v any) any {
	data, ok := v.(json.RawMessage)
	if !ok {
		var err error
		if data, err = json.Marshal(v); err != nil {
			t.Fatal(err)
		}
	}
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func clip(v any) string {
	data, _ := json.Marshal(v)
	if len(data) > 2000 {
		return string(data[:2000]) + "..."
	}
	return string(data)
}
