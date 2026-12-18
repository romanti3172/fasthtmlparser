package bench

import (
	"strings"
	"testing"

	"github.com/microcosm-cc/bluemonday"
	fh "github.com/romanti3172/fasthtmlparser"
)

// Sanitizing a whole page of untrusted HTML, parsing included, against github.com/microcosm-cc/bluemonday with
// its UGCPolicy (user-generated content), the most used HTML sanitizer of Go. Both keep text, links, images,
// lists and tables and drop scripts, styles, forms and event handlers; the defaults differ in details (bluemonday
// keeps relative URLs as they are and adds rel="nofollow"; fasthtmlparser makes them absolute when it has the page URL,
// which is not given here, and keeps the style attribute with plain CSS).
//
//	cd bench && go test -run '^$' -bench Sanitize -benchmem

var ugcPolicy = bluemonday.UGCPolicy()

func sanitizeFast(page string) string { return fh.SanitizeHTML(page) }

func sanitizeBluemonday(page string) string { return ugcPolicy.Sanitize(page) }

// TestSameSanitizedContent checks that both libraries keep the books and their links and drop the scripts.
func TestSameSanitizedContent(t *testing.T) {
	page := books + `<script>alert(1)</script><a href="javascript:alert(2)" onclick="alert(3)">x</a>`
	for name, sanitize := range map[string]func(string) string{"fasthtmlparser": sanitizeFast, "bluemonday": sanitizeBluemonday} {
		safe := sanitize(page)
		for _, want := range []string{"A Light in the ...", "catalogue/a-light-in-the-attic_1000/index.html", "£51.77"} {
			if !strings.Contains(safe, want) {
				t.Errorf("%s: no %q in the result", name, want)
			}
		}
		for _, unsafe := range []string{"<script", "alert(", "onclick"} {
			if strings.Contains(safe, unsafe) {
				t.Errorf("%s: %q in the result", name, unsafe)
			}
		}
	}
}

func BenchmarkSanitize(b *testing.B) {
	for _, p := range pages[:4] {
		b.Run(p.name+"/fasthtmlparser", func(b *testing.B) {
			b.SetBytes(int64(len(p.html)))
			for b.Loop() {
				sanitizeFast(p.html)
			}
		})
		b.Run(p.name+"/bluemonday", func(b *testing.B) {
			b.SetBytes(int64(len(p.html)))
			for b.Loop() {
				sanitizeBluemonday(p.html)
			}
		})
	}
}
