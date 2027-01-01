# fasthtmlparser

[![CI](https://github.com/romanti3172/fasthtmlparser/actions/workflows/ci.yml/badge.svg)](https://github.com/romanti3172/fasthtmlparser/actions/workflows/ci.yml)

Go port of [z3l.FastHtmlParser](https://github.com/romanti3172/z3l.FastHtmlParser): a fast, low-allocation HTML / XML
parser for scraping. `Parse` works on the string it is given without copying it, and the values it returns are substrings of
it, so a buffer must not be reused while they are in use.

**[fasthtmlparser.com](https://fasthtmlparser.com)** · [Documentation](https://fasthtmlparser.com/docs) · [Benchmarks](#benchmarks) · [License](#license)

## Features

- **CSS selectors and XPath 1.0**: `doc.CSS(...)`, `doc.XPath(...)`, compiled and cached.
- **Text as a reader sees it**, attributes decoded, links made absolute.
- **Forms** as a browser submits them: `form.Fields(nil)`.
- **HTML to Markdown** with tables, lists and code blocks: `doc.Markdown()`.
- **Article extraction** by the method of Mozilla's Readability: `doc.Article()`.
- **HTML sanitizer** for untrusted markup: `doc.Sanitize()`.
- **JSON-LD**: the schema.org products, prices and articles of a page: `doc.JSONLD()`.
- **The same results** as the .NET original and the ports to [other languages](https://fasthtmlparser.com/#languages), checked on the same test pages.

## Install

```
go get github.com/romanti3172/fasthtmlparser
```

Go 1.23 or later, no dependencies.

## Quick start

```go
html := `<article class="book"><h3><a href="b/1">A Light in the Attic</a></h3><p class="price">£51.77</p></article>`
doc := fasthtmlparser.ParseWithURL(html, "https://example.com/")

for _, book := range doc.CSS("article.book") {
	link := book.CSSFirst("h3 a")
	fmt.Println(link.Text(), link.Href(), book.CSSFirst("p.price").Text())
}
fmt.Println(doc.Markdown())
```

## Documentation

- [Documentation](https://fasthtmlparser.com/docs) and [guides](https://fasthtmlparser.com/guides): HTML to Markdown, article
  extraction, JSON-LD.
- Try it without installing: [the tag tree, CSS and XPath of any page](https://fasthtmlparser.com/#try), [a page as Markdown for RAG](https://fasthtmlparser.com/html-to-markdown-for-rag).
- Below: [the API in one page](#the-api-in-one-page), [forms](#forms), [HTML to Markdown](#html-to-markdown), [sanitizing HTML](#sanitizing-html), [structured data (JSON-LD)](#structured-data-json-ld), [article extraction](#article-extraction),
  [benchmarks](#benchmarks).

## The API in one page

```go
import "github.com/romanti3172/fasthtmlparser"

doc := fasthtmlparser.ParseWithURL(page, "https://example.com/catalog/") // or fasthtmlparser.Parse(page)

// search by name, class, id, attribute, text
for _, pod := range doc.FindAll(fasthtmlparser.By(fasthtmlparser.TagArticle).Class("product_pod")) {
    title := pod.Find(fasthtmlparser.By(fasthtmlparser.TagH3)).Find(fasthtmlparser.By(fasthtmlparser.TagA)).Attr("title")
    price := pod.Find(fasthtmlparser.By(fasthtmlparser.TagP).Class("price_color")).Text()
}

// CSS selectors, as querySelectorAll / querySelector / matches
doc.CSS("article.product_pod h3 > a")
doc.CSSFirst("ul#menu > li:last-child a").Attr("href")
doc.CSS("tr:has(> td.price)")
card.CSS("> span") // the children of card

// XPath 1.0
doc.XPath("//div[@class='card']//span[@class='price']")
doc.XPathValues("//a[contains(@href, '/product/')]/@href")
doc.XPathValue("//dt[.='Price']/following-sibling::dd[1]")
doc.XPathValue("count(//table//tr)") // "12"

// compile once, reuse on any number of pages and goroutines
var titles = fasthtmlparser.MustCompileXPath("//article//h3/a/@title")
titles.Values(doc)

// one-call shortcuts (FindByName*, FindAllByName*, IsName*, ParentByName, NextSiblingByName, Attribute*, ...)
pod := doc.FindByNameClass(fasthtmlparser.TagArticle, "product_pod")
pod.FindByNameItemprop(fasthtmlparser.TagSpan, "price").Text()
doc.FindByNameText(fasthtmlparser.TagDt, "Price").NextSiblingByName(fasthtmlparser.TagDd).Text()

// reading a tag
tag.Text()           // visible text, entities decoded
tag.TextLineBreaks() // <br> and block elements → new line, <p> and headings → paragraph
tag.Attr(fasthtmlparser.AttrDataSrc) // decoded value; AttrRaw: as written
tag.Href()           // absolute URL, resolved against the page URL; Src() for src
tag.HrefMailTo()     // the address of a mailto: link; HrefTelephone() for tel:
tag.Source()         // the opening tag without '<' and '>'
for _, a := range tag.Attributes() { // every attribute in source order: a.Name (lower case), a.Value (decoded), a.Body()
}

// navigation
tag.Parent(); tag.Children(); tag.NextSibling(); tag.PreviousSibling(); tag.Next(); tag.Previous()
tag.ParentMatching(fasthtmlparser.By(fasthtmlparser.TagTable))
tag.TextAfterUntil(fasthtmlparser.By(fasthtmlparser.TagBr)) // the source between the tag and the next <br>
```

Queries: `By(tag)`, `ByName("custom-tag")` or `Any()`, then `.Class`, `.ID`, `.Attr`, `.Text`, `.IDStartsWith`,
`.TextStartsWith`, `.Body`, `.BodyStartsWith`, `.Source`. The shortcuts take a `Tag`; for other names use a query:
`doc.Find(fasthtmlparser.ByName("my-widget").Class("x"))`. `Tag*` and `Attr*` constants cover about 250 tag and 230 attribute
names (HTML, SVG, MathML, RSS, Atom, sitemap); any other attribute name works as a string.

Every `*Node` method accepts nil and returns nil / "" / false, so chains never panic on a missing tag.
The string methods (`CSS`, `XPath`, ...) compile and cache the query and panic on an invalid one, as
`regexp.MustCompile` does; `CompileCSS` / `CompileXPath` return an error instead.

CSS: type, `*`, `#id`, `.class`, attribute selectors with all operators and the `i` / `s` flags, the four combinators,
selector lists, `:first-child`, `:last-child`, `:only-child`, `:*-of-type`, `:nth-child(An+B [of S])` and its relatives,
`:not()`, `:is()`, `:where()`, `:has()`, `:empty`, `:root`, `:scope`, `:link`, `:checked`, `:disabled`, `:enabled`,
`:required`, `:optional`, `:contains("text")`. XPath: all axes except namespace, predicates, `|`, the operators and all
XPath 1.0 functions, plus `ends-with()`, `lower-case()`, `upper-case()`. HTML rules apply: names are case-insensitive,
the string-value of an element is its visible text, attribute values and text are decoded.

## Forms

`Form()` gives the form of a tag (the `<form>` itself or the form a control belongs to), `Forms()` all forms of the page.
`Fields(submitter)` returns what a browser sends when the form is submitted, in document order.

```go
form := doc.Find(fasthtmlparser.By(fasthtmlparser.TagForm).ID("form1")).Form()

form.Action()     // absolute URL
form.Method()     // "get" / "post"
form.Fields(nil)  // [{__VIEWSTATE ...} {__EVENTVALIDATION ...} {txtSearch phone}]

// an ASP.NET postback: send the clicked button too
button := doc.Find(fasthtmlparser.By(fasthtmlparser.TagInput).Attr("name", "btnSearch"))
fields := form.Fields(button)
http.Post(form.Action(), "application/x-www-form-urlencoded", strings.NewReader(fields.Encode())) // in document order
fields.Values()   // as url.Values
```

As in a browser: controls without a name and disabled ones (also inside `<fieldset disabled>`) are left out, a checkbox
or radio button is sent only when checked (with its value or `on`), a `select` sends its selected option or the first
enabled one, an option without `value` sends its text, a `textarea` its text, controls outside the form with
`form="id"` belong to it, and submit buttons are sent only as the submitter. File inputs are left out.
`Controls()` lists the controls of the form.

## HTML to Markdown

`Markdown()` turns a page or one tag into Markdown (CommonMark with the GitHub tables, strikethrough and task lists):
headings, paragraphs, lists, links, images, tables, code blocks, quotes and emphasis. The output is the one of the .NET
version, byte for byte.

```go
doc := fasthtmlparser.ParseWithURL(page, "https://example.com/post/1")

doc.Markdown()                                                   // the whole page
doc.Find(fasthtmlparser.By(fasthtmlparser.TagArticle)).Markdown() // one part of it
doc.CSSFirst("table.specs").Markdown()                           // "| Name | Value |\n| --- | --- |\n| ..."

// less to read for a language model: links as their text, no images
doc.Find(fasthtmlparser.By(fasthtmlparser.TagMain)).MarkdownWith(fasthtmlparser.MarkdownOptions{NoLinks: true, NoImages: true})

fasthtmlparser.HTMLToMarkdown(html) // without a page URL: links stay as written
```

- Only what a browser shows is text: `head`, `script`, `style`, `noscript`, `template`, comments, `svg` and form
  controls are left out.
- Whitespace is collapsed as a browser collapses it; lines end with LF, and the result has no line break at its start or
  end.
- Text is escaped only where Markdown would read it as its own: `snake_case`, `2 * 3` and `[1]` stay as they are,
  `*text*` or a line that starts with `#` or `1.` get a backslash. Where `**` next to punctuation would not count as
  emphasis, an empty comment `<!---->` is put next to it.
- Links and images are absolute when the document has a page URL, as `Href()` and `Src()` give them; a link without an
  address, with `#` or with a script is written as its text. Lazy images (`data-src`, `data-lazy-src`, `data-original`)
  are written with their real address, a file packed into the page (`data:`) is left out.
- A table of data is written as a table (`colspan` and `rowspan` as empty cells, an empty heading row when it has none);
  a table used for the layout of a page (a single column, a table inside, `role="presentation"`) as the blocks in its
  cells. `<pre>` gives a fenced code block with the language of `class="language-…"`.
- A tag gives itself with its content: a heading `## Title`, a link `[text](address)`, a `<td>` its text. A nil tag or
  document gives `""`, and so does a page with nothing shown.

The conversion reads the tags as the parser recorded them, in one pass, and makes no object per tag: one allocation,
the result. Its time grows linearly with the page on any markup (100,000 nested lists or quotes, unclosed tags, tables
with huge `colspan` / `rowspan` are tested); lists and quotes are indented at most 64 chars deep.

## Sanitizing HTML

`Sanitize()` makes untrusted HTML safe to put in a page (comments, posts, e-mails, scraped content): an allowlist of
tags, attributes, URL schemes and CSS properties. The output is the one of the .NET version, byte for byte.

```go
safe := fasthtmlparser.SanitizeHTML(`<p onclick="steal()">Hi <script>alert(1)</script><a href="javascript:x()">me</a></p>`)
// <p>Hi <a>me</a></p>

// with the page URL, relative links and images are made absolute
doc := fasthtmlparser.ParseWithURL(page, "https://example.com/post/1")
doc.Sanitize()                                                   // the whole page
doc.Find(fasthtmlparser.By(fasthtmlparser.TagArticle)).Sanitize() // one tag with its content

options := fasthtmlparser.NewSanitizeOptions() // the defaults, in sets to change
options.LinkRel = "nofollow noopener"           // the rel of every kept link
options.AllowedTags.Add("iframe")               // video embeds
options.RemovedWithContent.Remove("iframe")
options.AllowedAttributes.Add("allowfullscreen")
options.AllowedAttributes.Remove("style")
comment := fasthtmlparser.SanitizeHTMLWith(html, options)
```

- The result is written anew, never copied from the input: every kept tag by its lower-case name with its kept
  attributes in double quotes, text and attribute values decoded and escaped, every opened element closed (where a
  browser would close it). Comments, end tags without a start and broken markup give nothing. Sanitizing the result
  again changes nothing.
- A tag that is not allowed is left out and its text stays; `script`, `style`, form controls, frames, objects, media,
  `title`, `svg` and `math` are left out with their content (`RemovedWithContent`).
- Never written, whatever the options say: event handlers (`on*`), `srcdoc`, and `script`, `style`, `template`,
  `noscript`, `noembed`, `noframes`, `xmp`, `plaintext`, `base`, `meta`, `link`, `frame`, `frameset`, `svg`, `math`.
- URL attributes (`href`, `src`, `srcset` candidate by candidate, `cite`, ...) keep only the allowed schemes (`http`,
  `https`, `mailto`, `tel`) or a relative URL; the scheme is found as a browser finds it (entities decoded, tabs and
  line breaks dropped, leading controls trimmed), so `jav&#x09;ascript:` and ` &#14; javascript:` are caught.
  `AllowDataImages` keeps `data:image/...` in `img src` (not SVG).
- `style` keeps the allowed CSS properties with plain values: none with `url(`, `expression`, `image`, a backslash, a
  comment or `<`.
- `AllowDataAttributes` keeps `data-*`; `AbsoluteURLs` (default true) makes relative URLs absolute against the page URL.

`SanitizeOptions` fields: `AllowedTags`, `AllowedAttributes`, `URLAttributes`, `AllowedSchemes`,
`AllowedCSSProperties`, `RemovedWithContent` (each a `StringSet`, case-insensitive, with `Add`, `Remove`, `Contains`),
`AllowDataAttributes`, `AllowDataImages`, `AbsoluteURLs`, `LinkRel`. Nil options are the defaults.

One pass over the tags as the parser recorded them: the time grows linearly with the page on any markup (100,000 nested
divs, unclosed paragraphs, list items and cells are tested).

## Structured data (JSON-LD)

`JSONLD()` reads the `<script type="application/ld+json">` blocks of a page: the products, offers, breadcrumbs,
articles and organizations it describes for search engines. The items are those of the .NET version, getter for getter.

```go
data := fasthtmlparser.ParseWithURL(html, "https://shop.example.com/p/1").JSONLD()
// or fasthtmlparser.ReadJSONLD(html, "https://shop.example.com/p/1")

if product := data.Find("Product"); product != nil { // at the top, in "@graph" or inside another item
	offer := product.GetItem("offers")
	price, _ := offer.GetDecimal("price")              // "1990.50" from 1990.50, "1990.50" or "1 990,50"
	fmt.Println(product.GetString("name"), price, offer.GetString("priceCurrency"))
	fmt.Println(product.GetURL("image"))               // absolute with the page URL, from a string or an ImageObject
}
for _, crumb := range data.Find("BreadcrumbList").GetItems("itemListElement") { // nil-safe
	fmt.Println(crumb.GetString("name"), crumb.GetURL("item"))
}
```

- `Items` are the items at the top of the blocks (arrays and `"@graph"` opened); `Find` / `FindAll` find a type at any
  depth (compared without the schema.org prefix and the case), `FindByID` and `GetItem(s)` follow `{"@id"}` references.
- Each `StructuredItem` has `Types` (schema.org prefixes stripped), `ID`, `Source`, `Position` (the byte offset of its
  `<script`), `Value` and the getters, which take the different ways sites write one thing: `GetString` (strings
  trimmed, `&amp;` decoded, numbers as written, the first of an array, the `"@value"` of a value object),
  `GetStrings`, `GetDecimal` (a JSON number or a string such as `"1 990,50"` or `"1,990.50"`, written as .NET writes
  its `decimal`: the scale kept, no exponent; `GetFloat` gives a `float64`), `GetURL` / `GetURLs` (a string, or the
  `url`, `contentUrl` or `@id` of an item, made absolute as `System.Uri` does), `GetItem` / `GetItems`, `Has`, `Is`.
  A missing value is `""` / `false` / nil where .NET returns null.
- `Value` is a `*JSONValue`: the item as the page wrote it, properties in order (a repeated one kept twice, the getters
  read the last one), numbers as their text. `Get(name)` reads a property; `json.Marshal` and `String()` write it.
- A block that is not JSON is read again with the usual mistakes put right (raw line breaks and bad escapes in strings,
  trailing commas, comments, CDATA, `<!-- -->`, several objects in one block, a block escaped as HTML); what still
  fails is in `Errors` (position and message); nothing panics.
- The JSON reader is the port's own (`jsonvalue.go`, no dependency): it accepts exactly what System.Text.Json accepts
  with the options of the .NET version (comments anywhere but before a `:`, trailing commas, 64 levels, several values
  one after another; no NaN, single quotes, leading zeros or bad escapes). `encoding/json` can neither skip comments
  nor keep the order and the repeats of the properties.
- The items have the form of JSON-LD whatever the source (`SourceJSONLD`): microdata and Open Graph will come as calls
  of their own.

## Article extraction

`Article()` finds the main content of a page by the method of Mozilla's Readability (the reader view of Firefox):
the article without the menus, sidebars, comments, ads and footers around it, with its title and metadata.

```go
doc := fasthtmlparser.ParseWithURL(html, "https://example.com/news/2026/11/foxes")

if doc.IsProbablyReadable() { // the quick test passes over lists and search pages
	if article := doc.Article(); article != nil {
		fmt.Println(article.Title, "by", article.Byline, article.PublishedTime)
		markdown := article.Markdown() // for a language model
		clean := article.Content       // clean HTML, safe to show
		_, _ = markdown, clean
	}
}
// or fasthtmlparser.ReadArticle(html, url) and fasthtmlparser.IsProbablyReadableHTML(html)
```

- `Title`, `Byline`, `Excerpt`, `SiteName`, `PublishedTime`, `Image` from JSON-LD (the first item of an article type;
  `{"@id"}` references are not followed: og:site_name and og:image are then what the site meant), Open Graph, Twitter
  and Dublin Core metadata, or from the page itself (`<title>` without the site name, a byline, the first paragraph);
  `Language` from `<html lang>`. A field the page does not give is `""`. `Image` is only an http(s) address.
- `Content` is the article as clean HTML, written by the sanitizer: paragraphs, headings, lists, tables of data, links,
  images (lazy ones from `data-src`) and code, absolute with the page URL. `Markdown()` and `TextContent()` are made
  from it; `Length()` is the length of `TextContent()` in UTF-16 code units, as .NET and JavaScript count it.
- The page is not changed: what Readability removes is marked in the tag list, the text of every element is counted
  in one pass, and the article is written by the sanitizer. Linear time on hostile markup (100,000 nested divs,
  headings or bylines, unclosed paragraphs and cells: under a second each).
- `IsProbablyReadableWith(minContentLength, minScore)` sets the thresholds of the quick test (140 chars, 20).
- Byte for byte the article of the .NET version, every field, on the 613 conformance pages and the 130 test pages of
  Mozilla Readability. On those, the text of the article matches the one Readability.js gives at 0.990 (mean F1 by
  words; go-shiori/go-readability, a port of Readability.js on x/net/html: 0.993).

## Same results as the .NET version

The conformance tests compare the Go port with z3l.FastHtmlParser 1.4.1 (.NET) on 121 pages: the test fixtures,
the broken-markup snippets of the .NET cross-check tests, extra edge cases (entities, raw text, comments, XML, custom
elements, 600-deep nesting, Unicode whitespace, links of every kind, line breaks), and every fixture with
`</li> </p> </td> </tr>` left out, plus three copies of each with random end tags dropped, names upper-cased and the page
cut off, and copies saved with CR LF and with a lone CR.

- `conformance_test.go`: every tag (over 15,000): names, parents, depths, positions (UTF-8 byte offsets), visible text,
  text with line breaks, 10 attribute values, the opening tag source, next / previous tag and sibling, children, the
  resolved href and src (against a page URL with an upper-case host and its default port), mailto: and tel: values,
  and the text after the tag must be identical.
- `conformance_query_test.go`: 569 queries, every string of the .NET XPath and CSS tests plus extra ones for the axes,
  functions and selectors. Whether each one compiles must be the same (119 are invalid); the 228 XPath and 222 CSS
  queries that compile are run on every page, on the document and from three tags of the page, and every CSS selector is
  also matched against every tag. Selected tags and values must be identical.

- `conformance_markdown_test.go`: `Markdown()` of every page (with links and images, without both, without images),
  `HTMLToMarkdown()` of its source without a page URL, and `Markdown()` of up to six blocks of each page with and without
  links: 3,746 strings on the 613 pages, byte for byte. `markdown_cases_test.go` and `markdown_test.go` hold the unit and
  hardening tests of the .NET version, and the test pages give the Markdown the .NET version saved next to them
  (`testdata/*/*.md`).
- `conformance_features_test.go`: `Attributes()` of every tag, and every form (action, method, enctype, controls, the
  fields with no submitter and with each control as the submitter) and the form of every tag, on the 121 pages above
  and on 492 pages made from the HTML of the .NET feature tests; compared with z3l.FastHtmlParser's current sources
  (`testdata/features`, which also holds the data of the features not ported yet).
- `conformance_sanitize_test.go`: `Sanitize()` of every page with the default options and with the two option sets of
  the conformance tool, `SanitizeHTML()` of its source without a page URL, and `Sanitize()` of up to six blocks of
  each page: 3,099 strings on the 613 pages, byte for byte. `sanitize_test.go` holds the unit tests (the XSS vectors),
  the hardening tests of the .NET version and a check of random broken markup: only allowed tags and attributes,
  no script URL, and a second pass changes nothing.
- `conformance_jsonld_test.go`: `JSONLD()` of every page: the items with their types, id, position and value (compared as
  JSON in order, numbers as text), what every getter gives for every property of every item, the positions of the
  blocks that could not be read, `FindAll` for every type and `FindByID` for every id: 60 items, 8 broken blocks and
  102 finds on the 613 pages, all identical. `jsonld_test.go` holds the unit and hardening tests of the .NET version.
  Beyond these, the reader, the getters and `decimal` parsing were compared with .NET 10 on 50,000 random broken blocks,
  170,000 random numbers and nine real pages (BBC, Guardian, Nike, New York Times, Wikipedia...): no difference but
  two that are documented below.

- `conformance_article_test.go`: `IsProbablyReadable()` and every field of `Article()` (title, byline, excerpt, site
  name, published time, image, language, content, text, length) on the 613 pages, and on the 130 test pages of Mozilla
  Readability (`testdata/features/expected-articles`; the pages are not in this repository: clone
  github.com/mozilla/readability and set `FHP_READABILITY_PAGES` to its `test/test-pages`, as CI does), all identical.
  `article_test.go` holds the unit and hardening tests of the .NET version. Beyond these, 10,500 random pages (Mozilla
  and conformance pages cut, spliced and sprinkled with bylines, hidden parts, sidebars, lazy images; metadata with
  Unicode spaces, `ſ`, the Kelvin sign, separators, odd image addresses) gave the same article as .NET 10.

All pass, with one documented exception (`knownDifferences`): on the page nested 600 levels deep, where the .NET result
depends on the order of an unstable sort.

Two intended differences: `TextLineBreaks` joins lines with `"\n"` on every OS (the .NET version uses
`Environment.NewLine`, "\r\n" on Windows; the conformance data is compared with "\n"), and a missing value is `""`
where the .NET version returns null. Links resolved against the page are written as .NET's `System.Uri` writes them
(host in lower case, no default port, readable escapes); absolute links are returned as written, as in .NET. JSON-LD: a
lone surrogate written as an escape (`"\ud800"`) is read as U+FFFD, where `JsonLd()` of the .NET version throws
`InvalidOperationException`; an IPv4 address in short form (`//1.2.3/`) is not expanded as `System.Uri` does
(`1.2.0.3`). `GetDecimal` returns the text of the number, since Go has no decimal type.

The expected output in `testdata/conformance/expected` is produced by `tools/conformance`: a small .NET program that
references the z3l.FastHtmlParser package; `make_inputs.py` and `make_queries.py` build the pages and the queries,
`make_feature_inputs.py` the feature pages (see `tools/conformance/README.md`).

## Benchmarks

`cd bench && go test -bench . -benchmem` (Go 1.27, AMD Ryzen 7 3800X, Windows). Medians of 3 runs.
goquery parses with golang.org/x/net/html and selects with cascadia; antchfx/htmlquery runs XPath on x/net/html.

Parse a page:

| Page | fasthtmlparser | x/net/html | Ratio | Memory fasthtmlparser | x/net/html | Allocs fasthtmlparser | x/net/html |
|---|---:|---:|---:|---:|---:|---:|---:|
| quotes, 11 KB | 26 μs | 285 μs | 11.1x | 6.2 KB | 96 KB | 2 | 2,498 |
| laptops, 38 KB | 76 μs | 976 μs | 12.9x | 18.6 KB | 302 KB | 2 | 7,886 |
| books, 51 KB | 88 μs | 971 μs | 11.1x | 24.7 KB | 287 KB | 2 | 6,707 |
| books x10, 510 KB | 0.85 ms | 9.55 ms | 11.3x | 232 KB | 2.82 MB | 2 | 66,895 |
| books without `</li>` `</p>` | 88 μs | 903 μs | 10.2x | 24.7 KB | 271 KB | 2 | 6,306 |

Scrape a page: parse and extract the records (`TestSameRecords*` check that every variant returns the same records).
Books: 20 × title, price, rating; quotes: 10 × text, author, tags.

| Task | fasthtmlparser | Other | Ratio | Memory fasthtmlparser | Other | Allocs fasthtmlparser | Other |
|---|---:|---:|---:|---:|---:|---:|---:|
| books, `Find` / goquery | 113 μs | 1,072 μs | 9.5x | 29.3 KB | 307 KB | 15 | 7,391 |
| books, CSS / goquery | 118 μs | 1,072 μs | 9.1x | 31.4 KB | 307 KB | 136 | 7,391 |
| books, XPath / htmlquery | 250 μs | 1,194 μs | 4.8x | 119 KB | 362 KB | 1,943 | 9,158 |
| quotes, `Find` / goquery | 41 μs | 336 μs | 8.1x | 10.2 KB | 109 KB | 58 | 2,921 |
| quotes, CSS / goquery | 45 μs | 333 μs | 7.5x | 11.1 KB | 109 KB | 109 | 2,921 |

HTML to Markdown (`bench/markdown_bench_test.go`): parse and convert a page with absolute links, against
[html-to-markdown v2](https://github.com/JohannesKaufmann/html-to-markdown) (v2.5.2), the most used HTML → Markdown
library of Go. Medians of 5 runs.

| Page | fasthtmlparser | html-to-markdown | Ratio | Memory fasthtmlparser | html-to-markdown | Allocs fasthtmlparser | html-to-markdown |
|---|---:|---:|---:|---:|---:|---:|---:|
| quotes, 11 KB | 89 μs | 1,004 μs | 11.3x | 12.4 KB | 315 KB | 22 | 5,951 |
| laptops, 38 KB | 192 μs | 2,311 μs | 12.0x | 27.0 KB | 726 KB | 22 | 14,923 |
| books, 51 KB | 262 μs | 3,665 μs | 14.0x | 41.9 KB | 1.13 MB | 29 | 16,774 |
| books x10, 510 KB | 2.52 ms | 32.4 ms | 12.9x | 459 KB | 11.6 MB | 130 | 166,782 |

Sanitize (`bench/sanitize_bench_test.go`): parse and sanitize a page, against
[bluemonday](https://github.com/microcosm-cc/bluemonday) v1.0.27 with `UGCPolicy()`, the most used HTML sanitizer of
Go. Medians of 5 runs.

| Page | fasthtmlparser | bluemonday | Ratio | Memory fasthtmlparser | bluemonday | Allocs fasthtmlparser | bluemonday |
|---|---:|---:|---:|---:|---:|---:|---:|
| quotes, 11 KB | 117 μs | 492 μs | 4.2x | 30.6 KB | 128 KB | 32 | 4,009 |
| laptops, 38 KB | 293 μs | 1,376 μs | 4.7x | 83.5 KB | 338 KB | 7 | 11,126 |
| books, 51 KB | 371 μs | 1,554 μs | 4.2x | 137 KB | 475 KB | 19 | 11,686 |
| books x10, 510 KB | 3.54 ms | 16.3 ms | 4.6x | 1.43 MB | 4.43 MB | 147 | 116,678 |

JSON-LD (`bench/jsonld_bench_test.go`): from the HTML string to the JSON of the page's `ld+json` blocks, against the
usual Go way, goquery finding the blocks and encoding/json reading each into an `any` (no repairs, no items out of
`"@graph"`: less work than `JSONLD()`); `TestSameJSONLDBlocks` checks that both read the same blocks. The real pages
are not in the repository (`JSONLD_PAGES=<dir>` adds them). Medians of 5 runs.

| Page | fasthtmlparser | goquery + encoding/json | Ratio | Memory fasthtmlparser | goquery + encoding/json | Allocs fasthtmlparser | goquery + encoding/json |
|---|---:|---:|---:|---:|---:|---:|---:|
| books + a product block, 51 KB | 184 μs | 1,676 μs | 9.1x | 25.8 KB | 283 KB | 14 | 6,759 |
| BBC News, 384 KB | 606 μs | 6,611 μs | 10.9x | 68 KB | 1,309 KB | 19 | 22,519 |
| Nike product page, 816 KB | 881 μs | 10,897 μs | 12.4x | 212 KB | 2,470 KB | 228 | 40,652 |
| New York Times, 945 KB | 412 μs | 11,608 μs | 28.2x | 71 KB | 3,586 KB | 119 | 17,022 |
| Wikipedia, 1.0 MB | 3,244 μs | 41,854 μs | 12.9x | 413 KB | 5,601 KB | 33 | 139,747 |
| The Guardian, 1.1 MB | 358 μs | 10,921 μs | 30.5x | 53 KB | 3,919 KB | 27 | 21,558 |

Article (`bench/article_bench_test.go`): from the HTML string to the title and the text of the article, against
go-shiori/go-readability (Readability.js on x/net/html), on the test pages of Mozilla Readability used by the .NET
benchmarks (`FHP_READABILITY_PAGES=<dir>`) and two pages of the repository. Medians of 5 runs.

| Page | fasthtmlparser | go-readability | Ratio | Memory fasthtmlparser | go-readability | Allocs fasthtmlparser | go-readability |
|---|---:|---:|---:|---:|---:|---:|---:|
| laptops, 38 KB | 496 μs | 10,311 μs | 20.8x | 125 KB | 5,589 KB | 221 | 40,205 |
| books, 51 KB | 1,885 μs | 20,175 μs | 10.7x | 685 KB | 18,896 KB | 1,868 | 50,738 |
| Ars Technica, 56 KB | 552 μs | 4,713 μs | 8.5x | 156 KB | 2,732 KB | 110 | 12,122 |
| Medium, 120 KB | 1,438 μs | 16,591 μs | 11.5x | 358 KB | 20,294 KB | 685 | 18,693 |
| Wikipedia, 244 KB | 5,045 μs | 24,384 μs | 4.8x | 1,755 KB | 14,765 KB | 4,877 | 83,758 |
| New York Times, 309 KB | 2,613 μs | 15,795 μs | 6.0x | 642 KB | 8,361 KB | 2,362 | 61,194 |
| The Guardian, 1.1 MB | 1,847 μs | 28,739 μs | 15.6x | 438 KB | 14,988 KB | 468 | 36,443 |

Text quality on the 130 pages (`TestArticleQuality`, mean word F1 against Readability.js): 0.990 and 0.993.

The XPath engine builds node-sets per step; that is where its allocations come from, and the first thing to optimize.

## Layout

- `parse.go`: the scanner and the HTML5 optional-end-tag rules (port of `ParsingCore.cs`)
- `attr.go`, `decode.go`, `text.go`, `textlines.go`: attributes, character references, visible text, text with line breaks
- `document.go`: `Document`, `Node`, `Query`, search and navigation; `links.go`: href / src, mailto:, tel:
- `forms.go`: `Form`, `Forms`, the fields a form submits
- `article.go`, `article_metadata.go`, `article_patterns.go`: `Article`, `IsProbablyReadable` (port of
  `Core/Readability/ArticleExtractor*.cs`) and Readability's patterns as .NET reads them
- `markdown.go`, `markdown_output.go`, `markdown_tables.go`: HTML to Markdown (port of `Core/Markdown`)
- `sanitize.go`, `sanitize_options.go`: the HTML sanitizer and its options (port of `Core/Sanitizer`, `SanitizeOptions.cs`)
- `jsonld.go`, `jsonld_reader.go`, `jsonld_decimal.go`: structured data (port of `StructuredData.cs`, `StructuredItem.cs`,
  `Core/JsonLd`, and .NET's `decimal` parsing); `jsonvalue.go`: `JSONValue` and the JSON reader
- `css.go`: CSS selectors; `xpath.go`, `xpath_compile.go`: XPath 1.0
- `shortcuts.go`, `shortcuts_gen.go`: the one-call shortcuts, generated by `go generate` (`internal/genshortcuts`)
- `names_gen.go`, `attributes_gen.go`, `entities_gen.go`: generated from the C# sources by
  `go run ./internal/gen <path to src/z3l.FastHtmlParser>`
- `bench/`: benchmarks in their own module, so the library has no dependencies
- `tools/conformance/`: builds the conformance data from the .NET version

## Other languages

The same parser is available for:

| Language | Package | Source |
|---|---|---|
| C# (.NET 9 and 10) | [z3l.FastHtmlParser](https://www.nuget.org/packages/z3l.FastHtmlParser) on NuGet | [romanti3172/z3l.FastHtmlParser](https://github.com/romanti3172/z3l.FastHtmlParser) |
| Go | `github.com/romanti3172/fasthtmlparser` | [romanti3172/fasthtmlparser](https://github.com/romanti3172/fasthtmlparser) |
| Rust | [fasthtmlparser](https://crates.io/crates/fasthtmlparser) on crates.io | [romanti3172/fasthtmlparser-rs](https://github.com/romanti3172/fasthtmlparser-rs) |
| JavaScript / TypeScript | [z3l-fasthtmlparser](https://www.npmjs.com/package/z3l-fasthtmlparser) on npm | [romanti3172/fasthtmlparser-js](https://github.com/romanti3172/fasthtmlparser-js) |
| Python | [fasthtmlparser](https://pypi.org/project/fasthtmlparser/) on PyPI | [romanti3172/fasthtmlparser-py](https://github.com/romanti3172/fasthtmlparser-py) |

## License

**Source-available.** Free for individuals and for companies with fewer than 100 people and under about USD 1 million
annual revenue, commercial use included. Larger organizations pay once: USD 1,000 for every z3l library, all versions
([commercial license](https://github.com/romanti3172/z3l.FastHtmlParser/blob/main/COMMERCIAL-LICENSE.md),
[pricing](https://fasthtmlparser.com/#pricing)).

The free part is the [PolyForm Small Business License 1.0.0](https://polyformproject.org/licenses/small-business/1.0.0)
(SPDX `PolyForm-Small-Business-1.0.0`) with additional permissions: see [LICENSE.md](LICENSE.md). It is not an
OSI open-source license.
