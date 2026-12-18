package fasthtmlparser

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"unicode/utf16"
)

// JSON-LD compared with what z3l.FastHtmlParser (.NET) makes of the same pages: every field of "jsonLd" in the
// feature data (tools/conformance/README.md, Features.cs) on both sets of pages: the items with their types, id,
// position, value (as JSON: property order and repeated properties kept, numbers as written) and what every getter
// gives for every property; the positions of the blocks that could not be read; FindAll for every type and FindByID
// for every id on the page.

func TestFeatureConformanceJSONLD(t *testing.T) {
	pages, withData, items, errors, finds, mismatches := 0, 0, 0, 0, 0, 0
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
			var want struct {
				JSONLD json.RawMessage `json:"jsonLd"`
			}
			if err := json.Unmarshal(data, &want); err != nil {
				t.Fatal(file, err)
			}

			doc := ParseWithURL(string(source), conformancePageURL)
			got := dumpJSONLD(doc.JSONLD())
			pages++
			if len(got.items) > 0 || len(got.errors) > 0 {
				withData++
			}
			items += len(got.items)
			errors += len(got.errors)
			finds += len(got.findAll) + len(got.findByID)

			if problem := compareJSONLD(t, got, want.JSONLD); problem != "" {
				mismatches++
				t.Errorf("%s:\n%s", file, problem)
			}
		}
	}
	t.Logf("%d pages (%d with JSON-LD): %d items, %d errors, %d finds; %d pages differ", pages, withData, items, errors, finds, mismatches)
}

// compareJSONLD compares a dump with the .NET one as JSON, in order, numbers as their text; "" when they are equal.
func compareJSONLD(t *testing.T, got jsonLDDump, want []byte) string {
	g, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	gv, wv := orderedJSON(t, g), orderedJSON(t, want)
	if reflect.DeepEqual(gv, wv) {
		return ""
	}
	return fmt.Sprintf("  go:   %s\n  .net: %s", clipBytes(g), clipBytes(want))
}

func clipBytes(b []byte) string {
	if len(b) > 3000 {
		return string(b[:3000]) + "..."
	}
	return string(b)
}

// orderedJSON reads JSON into a form for reflect.DeepEqual that keeps the order of the properties: an object is a
// list of name / value pairs; numbers are json.Number (their text).
func orderedJSON(t *testing.T, data []byte) any {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var read func() any
	read = func() any {
		tok, err := d.Token()
		if err != nil {
			t.Fatal(err)
		}
		switch tok {
		case json.Delim('{'):
			list := []any{"{"}
			for d.More() {
				name, err := d.Token()
				if err != nil {
					t.Fatal(err)
				}
				list = append(list, name, read())
			}
			if _, err := d.Token(); err != nil {
				t.Fatal(err)
			}
			return list
		case json.Delim('['):
			list := []any{"["}
			for d.More() {
				list = append(list, read())
			}
			if _, err := d.Token(); err != nil {
				t.Fatal(err)
			}
			return list
		}
		return tok
	}
	return read()
}

// jsonLDDump is what Features.cs writes for "jsonLd", in the same order.
type jsonLDDump struct {
	items, errors     []any
	findAll, findByID jsonObject
}

func (d jsonLDDump) MarshalJSON() ([]byte, error) {
	return json.Marshal(jsonObject{{"items", d.items}, {"errors", d.errors}, {"findAll", d.findAll}, {"findById", d.findByID}})
}

// jsonObject is an object whose properties are written in their order.
type jsonObject []jsonProperty

type jsonProperty struct {
	name  string
	value any
}

func (o jsonObject) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, p := range o {
		if i > 0 {
			b.WriteByte(',')
		}
		name, _ := json.Marshal(p.name)
		b.Write(name)
		b.WriteByte(':')
		value, err := json.Marshal(p.value)
		if err != nil {
			return nil, err
		}
		b.Write(value)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func orNull(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func shortDump(it *StructuredItem) jsonObject {
	return jsonObject{{"types", it.Types}, {"id", orNull(it.ID)}, {"value", it.Value}}
}

func dumpJSONLD(data *StructuredData) jsonLDDump {
	d := jsonLDDump{items: []any{}, errors: []any{}, findAll: jsonObject{}, findByID: jsonObject{}}
	for _, item := range data.Items {
		getters := jsonObject{}
		seen := map[string]bool{}
		for _, m := range item.Value.Members {
			name := m.Name
			if seen[name] {
				continue // a repeated property: the getters read the last one
			}
			seen[name] = true
			var decimal any
			if s, ok := item.GetDecimal(name); ok {
				decimal = s
			}
			found := []any{}
			for _, i := range item.GetItems(name) {
				found = append(found, shortDump(i))
			}
			getters = append(getters, jsonProperty{name, jsonObject{
				{"string", orNull(item.GetString(name))},
				{"strings", item.GetStrings(name)},
				{"decimal", decimal},
				{"url", orNull(item.GetURL(name))},
				{"urls", item.GetURLs(name)},
				{"items", found},
			}})
		}
		d.items = append(d.items, jsonObject{
			{"types", item.Types},
			{"id", orNull(item.ID)},
			{"position", item.Position},
			{"value", item.Value},
			{"getters", getters},
		})
	}
	for _, e := range data.Errors {
		d.errors = append(d.errors, e.Position)
	}

	types, ids := map[string]bool{}, map[string]bool{}
	for _, item := range data.Items {
		collectTypesAndIDs(item.Value, types, ids, 0)
	}
	for _, typ := range ordinalSorted(types) {
		found := []any{}
		for _, i := range data.FindAll(typ) {
			found = append(found, shortDump(i))
		}
		d.findAll = append(d.findAll, jsonProperty{typ, found})
	}
	for _, id := range ordinalSorted(ids) {
		var found any
		if i := data.FindByID(id); i != nil {
			found = shortDump(i)
		}
		d.findByID = append(d.findByID, jsonProperty{id, found})
	}
	return d
}

func collectTypesAndIDs(v *JSONValue, types, ids map[string]bool, depth int) {
	if depth > 64 {
		return
	}
	switch v.Kind {
	case JSONArray:
		for i := range v.Items {
			collectTypesAndIDs(&v.Items[i], types, ids, depth+1)
		}
	case JSONObject:
		for i := range v.Members {
			m := &v.Members[i]
			switch {
			case m.Name == "@type":
				switch m.Value.Kind {
				case JSONString:
					types[m.Value.Text] = true
				case JSONArray:
					for _, t := range m.Value.Items {
						if t.Kind == JSONString {
							types[t.Text] = true
						}
					}
				}
			case m.Name == "@id" && m.Value.Kind == JSONString:
				ids[m.Value.Text] = true
			default:
				collectTypesAndIDs(&m.Value, types, ids, depth+1)
			}
		}
	}
}

// ordinalSorted: the keys in the order of StringComparer.Ordinal (UTF-16 code units).
func ordinalSorted(set map[string]bool) []string {
	list := make([]string, 0, len(set))
	for s := range set {
		list = append(list, s)
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := utf16.Encode([]rune(list[i])), utf16.Encode([]rune(list[j]))
		for k := 0; k < len(a) && k < len(b); k++ {
			if a[k] != b[k] {
				return a[k] < b[k]
			}
		}
		return len(a) < len(b)
	})
	return list
}
