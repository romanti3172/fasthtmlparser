# Changelog

Releases before this file are described in the GitHub releases and tags of the repository.

## Unreleased

Bringing the port up to z3l.FastHtmlParser 1.9 (to be released as 1.10.0 with the .NET version and the other ports).

### Added

- `Node.Attributes()`: every attribute of a tag in source order, as a browser reads them: names in lower case, values
  decoded, of duplicate names only the first. Each `Attribute` has `Name`, `Value`, `Body()` (as written) and
  `HasValue()`. `Attrs` (raw names and values) stays as it was.
- Forms: `Node.Form()`, `Document.Forms()`, `Node.Forms()`; `Form` has `Action()`, `Method()`, `Enctype()`,
  `Controls()` and `Fields(submitter)`: the name / value pairs a browser submits, by the HTML form-submission rules
  (disabled controls and fieldsets, checkboxes and radio buttons, selects, textareas, `form="id"`, the submitter,
  image buttons, CR LF line breaks). `Fields` has `Encode()` (urlencoded, in document order) and `Values()`.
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

### Fixed

- `Href()`, `Src()` and the other resolved links keep a relative link as it is written, as `System.Uri` in the .NET
  version does: net/url escaped the whole path anew when it had a space or a non-ASCII char (`/a b/c(d)` gave
  `c%28d%29`, `a%2Fb` gave `a/b`), and a link with a control char, a lone `%` or a `:` in its first segment
  (`java script:x`) was not resolved at all. `\` in the path becomes `/`, a lone `%` becomes `%25`.
- The link `#` resolved to the page with the page's own fragment (`page#top`); it is now `page#`, as in .NET: the
  fragment is always the link's, an empty one included (`a#` gives `.../a#`).
