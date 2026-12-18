package bench

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	fh "github.com/romanti3172/fasthtmlparser"
)

// The JSON-LD of a page: from the HTML string to the JSON of its <script type="application/ld+json"> blocks, against
// the usual Go way: goquery finds the blocks and encoding/json reads each into an any. That only trims the block and
// takes off CDATA, with no other repairs and no items out of "@graph", so it does less than JSONLD().
//
// The repository has no page with real JSON-LD (third-party content), so the books page with a product block stands
// in; JSONLD_PAGES=<dir> adds the *.html pages of a directory (as JsonLdBenchmarks of the .NET version does with
// benchmarks/local/jsonld-*.html).
//
//	cd bench && go test -run '^$' -bench JSONLD -benchmem

const jsonLDURL = "https://example.com/p/1"

func jsonLDPages() []struct{ name, html string } {
	block := `<script type="application/ld+json">{"@context":"https://schema.org","@type":"Product","name":"A Light in the Attic","offers":{"@type":"Offer","price":"51.77","priceCurrency":"GBP"}}</script></head>`
	list := []struct{ name, html string }{{"books_51KB_with_JSON-LD", strings.Replace(books, "</head>", block, 1)}}
	if dir := os.Getenv("JSONLD_PAGES"); dir != "" {
		files, _ := filepath.Glob(filepath.Join(dir, "*.html"))
		sort.Strings(files)
		for _, file := range files {
			data, err := os.ReadFile(file)
			if err != nil {
				panic(err)
			}
			list = append(list, struct{ name, html string }{strings.TrimSuffix(filepath.Base(file), ".html"), string(data)})
		}
	}
	return list
}

func jsonLDFast(page string) *fh.StructuredData { return fh.ParseWithURL(page, jsonLDURL).JSONLD() }

func jsonLDGoquery(page string) []any {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(page))
	if err != nil {
		panic(err)
	}
	var values []any
	doc.Find(`script[type="application/ld+json"]`).Each(func(_ int, s *goquery.Selection) {
		text := strings.TrimSpace(s.Text())
		text = strings.TrimSuffix(strings.TrimPrefix(text, "<![CDATA["), "]]>")
		var v any
		if json.Unmarshal([]byte(text), &v) == nil {
			values = append(values, v)
		}
	})
	return values
}

// TestSameJSONLDBlocks checks that both read the same blocks of every page: an error is not a faster result.
func TestSameJSONLDBlocks(t *testing.T) {
	for _, p := range jsonLDPages() {
		data := jsonLDFast(p.html)
		blocks := map[int]bool{}
		for _, item := range data.Items {
			blocks[item.Position] = true
		}
		if len(data.Errors) > 0 || len(blocks) == 0 || len(blocks) != len(jsonLDGoquery(p.html)) {
			t.Errorf("%s: %d blocks (%d errors) here, %d by goquery + encoding/json", p.name, len(blocks), len(data.Errors), len(jsonLDGoquery(p.html)))
		}
	}
	product := jsonLDFast(jsonLDPages()[0].html).Find("Product")
	if price, _ := product.GetItem("offers").GetDecimal("price"); product.GetString("name") != "A Light in the Attic" || price != "51.77" {
		t.Errorf("the product: %v", product)
	}
}

func BenchmarkJSONLD(b *testing.B) {
	for _, p := range jsonLDPages() {
		b.Run(p.name+"/fasthtmlparser", func(b *testing.B) {
			b.SetBytes(int64(len(p.html)))
			for b.Loop() {
				jsonLDFast(p.html)
			}
		})
		b.Run(p.name+"/goquery+encoding-json", func(b *testing.B) {
			b.SetBytes(int64(len(p.html)))
			for b.Loop() {
				jsonLDGoquery(p.html)
			}
		})
	}
}
