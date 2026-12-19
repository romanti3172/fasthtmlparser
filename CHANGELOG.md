# Changelog

Releases before this file are described in the GitHub releases and tags of the repository.

## 1.10.0 (2026-12-19)

The port catches up with z3l.FastHtmlParser and takes its version number: from 1.10.0 the .NET library and every
port are released together, with the same features and the same results on the same conformance data.

### Added

- `Node.Attributes()`: every attribute of a tag in source order, as a browser reads them: names in lower case, values
  decoded, of duplicate names only the first. Each `Attribute` has `Name`, `Value`, `Body()` (as written) and
  `HasValue()`. `Attrs` (raw names and values) stays as it was.
- Forms: `Node.Form()`, `Document.Forms()`, `Node.Forms()`; `Form` has `Action()`, `Method()`, `Enctype()`,
  `Controls()` and `Fields(submitter)`: the name / value pairs a browser submits, by the HTML form-submission rules
  (disabled controls and fieldsets, checkboxes and radio buttons, selects, textareas, `form="id"`, the submitter,
  image buttons, CR LF line breaks). `Fields` has `Encode()` (urlencoded as a browser does it, in document order) and `Values()`.
- Conformance with the .NET version for these features (`conformance_features_test.go`) on 613 pages. The conformance
  tool in `tools/conformance` is the new canonical copy from z3l.FastHtmlParser, and `testdata/features` holds the
  .NET data of all features (Markdown, Sanitize, JSON-LD and Article too, for the next stages).
- HTML to Markdown: `Document.Markdown()`, `Node.Markdown()`, `HTMLToMarkdown(html)` and their `MarkdownWith`
  variants with `MarkdownOptions{NoLinks, NoImages}`. CommonMark with the GitHub tables, strikethrough and task lists:
  headings, lists, links and images (absolute with the page URL, lazy images), tables with `colspan` / `rowspan`
  (layout tables as blocks), code blocks with their language, quotes, emphasis; text escaped only where Markdown would
  read it. One pass over the tags, linear time on any markup, one allocation (the result) for a page without links.
  Byte for byte the output of the .NET version: 3,746 strings on 613 pages (`conformance_markdown_test.go`), the unit
  and hardening tests of the .NET version, and the Markdown it saved for the test pages.
- Benchmark of `Markdown()` against github.com/JohannesKaufmann/html-to-markdown v2 (`bench/markdown_bench_test.go`).
- `Sanitize()`: an allowlist HTML sanitizer for untrusted HTML. `Document.Sanitize()`, `Node.Sanitize()`,
  `SanitizeHTML(html)` and their `SanitizeWith` variants with `SanitizeOptions` (`NewSanitizeOptions()`: the allowed
  tags, attributes, URL attributes, schemes and CSS properties, the tags removed with their content, data attributes,
  data images, absolute URLs, a `rel` for every link). The result is written anew: kept tags in lower case with
  quoted, escaped attributes, every element closed, text escaped; event handlers, `srcdoc`, `script`, `style`,
  `template`, `svg`, `math` and the other raw-text and foreign tags are never written; URLs keep only allowed schemes,
  found as a browser finds them; CSS only plain values. One pass, linear time on any markup, idempotent. Byte for byte
  the output of the .NET version: 3,099 strings on 613 pages (`conformance_sanitize_test.go`), plus the unit, hardening
  and random-markup tests of the .NET version (`sanitize_test.go`).
- Benchmark of `Sanitize()` against github.com/microcosm-cc/bluemonday (UGCPolicy) (`bench/sanitize_bench_test.go`).
- Structured data: `Document.JSONLD()` and `ReadJSONLD(html, pageURL)` read the `<script type="application/ld+json">`
  blocks of a page into `StructuredData` (`Items`, `Errors`, `Find`, `FindAll`, `FindByID`) of `StructuredItem`s
  (`Types` without the schema.org prefixes, `ID`, `Source`, `Position`, `Value`, and the getters `GetString`,
  `GetStrings`, `GetDecimal`, `GetFloat`, `GetURL`, `GetURLs`, `GetItem`, `GetItems` that follow `{"@id"}` references,
  `Has`, `Is`). Arrays and `"@graph"` are opened; a broken block is read again with the usual mistakes put right (raw
  line breaks and bad escapes in strings, comments, trailing commas, CDATA, several objects, a block escaped as HTML).
  `JSONValue` keeps the JSON as written: property order, repeated properties, numbers as text. Its reader accepts what
  System.Text.Json accepts with the options of the .NET version. Identical to the .NET version on the conformance data
  (`conformance_jsonld_test.go`: every getter of every property), plus the unit and hardening tests of the .NET version.
- Benchmark of `JSONLD()` against goquery + encoding/json (`bench/jsonld_bench_test.go`).
- Article extraction by the method of Mozilla's Readability: `Document.Article()` and `ReadArticle(html, pageURL)`
  give an `Article` (`Title`, `Byline`, `Excerpt`, `SiteName`, `PublishedTime`, `Image`, `Language`, `Content` as
  clean HTML written by the sanitizer, `TextContent()`, `Markdown()`, `Length()` in UTF-16 code units);
  `Document.IsProbablyReadable()`, `IsProbablyReadableWith(minContentLength, minScore)` and
  `IsProbablyReadableHTML(html)` are the quick test. Metadata from JSON-LD (no `{"@id"}` references followed), Open
  Graph, Twitter and Dublin Core. The page is not changed (what Readability removes is marked in the tag list), linear
  time on hostile markup. Byte for byte the result of the .NET version on the 613 conformance pages and the 130 test
  pages of Mozilla Readability (`conformance_article_test.go`; CI clones those pages at a pinned commit), plus the unit
  and hardening tests of the .NET version (`article_test.go`) and 10,500 random pages compared with .NET 10.
- Benchmark of `Article()` against github.com/go-shiori/go-readability (`bench/article_bench_test.go`), with the text
  quality of both against Readability.js.

### Fixed

- `Href()`, `Src()` and the other resolved links keep a relative link as it is written, as `System.Uri` in the .NET
  version does: net/url escaped the whole path anew when it had a space or a non-ASCII char (`/a b/c(d)` gave
  `c%28d%29`, `a%2Fb` gave `a/b`), and a link with a control char, a lone `%` or a `:` in its first segment
  (`java script:x`) was not resolved at all. `\` in the path becomes `/`, a lone `%` becomes `%25`.
- The link `#` resolved to the page with the page's own fragment (`page#top`); it is now `page#`, as in .NET: the
  fragment is always the link's, an empty one included (`a#` gives `.../a#`).
- Resolved links as `System.Uri` writes them in three more cases, found by comparing JSON-LD addresses with .NET:
  the dot segments are removed as RFC 3986 says (`a/..//x` keeps its `//`; net/url dropped it), a second `#` in the
  fragment stays a `#` (not `%23`), `U+FFFD` stays escaped (`%EF%BF%BD`), and an IPv6 host keeps its brackets.
