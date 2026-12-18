package fasthtmlparser

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// JSONLD() and the item model, ported from JsonLdTests.cs of the .NET version: the blocks of a page as the shops
// write them, the mistakes in them that are put right, and the getters.

func readJSONLDPage(html string, url ...string) *StructuredData {
	if len(url) > 0 {
		return ParseWithURL(html, url[0]).JSONLD()
	}
	return Parse(html).JSONLD()
}

func jsonLDPage(blocks ...string) string {
	var b strings.Builder
	b.WriteString("<html><head>")
	for _, block := range blocks {
		b.WriteString(`<script type="application/ld+json">` + block + `</script>`)
	}
	b.WriteString("</head><body></body></html>")
	return b.String()
}

func firstTypes(items []*StructuredItem) []string {
	list := []string{}
	for _, it := range items {
		list = append(list, it.Types[0])
	}
	return list
}

func jsonLDEqual[T any](t *testing.T, got, want T, what ...any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%v: got %#v, want %#v", what, got, want)
	}
}

func decimalOf(t *testing.T, it *StructuredItem, property string) string {
	t.Helper()
	s, ok := it.GetDecimal(property)
	if !ok {
		return "<none>"
	}
	return s
}

// ----- what the shops write -----

func TestJSONLDProductWithAnOffer(t *testing.T) {
	data := readJSONLDPage(jsonLDPage(`{"@context":"https://schema.org","@type":"Product","name":"X","offers":{"@type":"Offer","price":"21699","priceCurrency":"RUB"}}`))
	jsonLDEqual(t, len(data.Items), 1)
	jsonLDEqual(t, len(data.Errors), 0)
	product := data.Items[0]
	jsonLDEqual(t, product.Source, SourceJSONLD)
	jsonLDEqual(t, product.Types, []string{"Product"})
	jsonLDEqual(t, product.Is("Product"), true)
	jsonLDEqual(t, product.Is("product"), true)
	jsonLDEqual(t, product.Is("https://schema.org/Product"), true)
	jsonLDEqual(t, product.Is("Offer"), false)
	jsonLDEqual(t, product.GetString("name"), "X")

	offer := product.GetItem("offers")
	jsonLDEqual(t, offer.Is("Offer"), true)
	jsonLDEqual(t, decimalOf(t, offer, "price"), "21699")
	jsonLDEqual(t, offer.GetString("price"), "21699")
	jsonLDEqual(t, offer.GetString("priceCurrency"), "RUB")
	jsonLDEqual(t, data.Find("Product") == product, true)
	jsonLDEqual(t, decimalOf(t, data.Find("Offer"), "price"), "21699")
	f, ok := offer.GetFloat("price")
	jsonLDEqual(t, f, 21699.0)
	jsonLDEqual(t, ok, true)
}

func TestJSONLDGraphIsOpened(t *testing.T) {
	data := readJSONLDPage(jsonLDPage(`
{"@context":"https://schema.org/","@graph":[{"@type":"BreadcrumbList","itemListElement":[{"@type":"ListItem","position":1,"name":"Главная","item":"https://www.mvideo.ru/"}]},
{"@type":"Product","name":"Смартфон Apple iPhone 16 128GB Black (без RuStore)","sku":"30074323","brand":{"@type":"Brand","name":"Apple"},
"offers":{"@type":"Offer","url":"https://www.mvideo.ru/products/30074323","price":69999,"priceCurrency":"RUB","availability":"https://schema.org/InStock"}}]}`))

	jsonLDEqual(t, firstTypes(data.Items), []string{"BreadcrumbList", "Product"})
	product := data.Find("Product")
	jsonLDEqual(t, product.GetItem("brand").GetString("name"), "Apple")
	jsonLDEqual(t, product.GetString("sku"), "30074323")
	jsonLDEqual(t, decimalOf(t, product.GetItem("offers"), "price"), "69999")
	jsonLDEqual(t, product.GetItem("offers").GetString("price"), "69999")
	jsonLDEqual(t, product.GetItem("offers").GetString("availability"), "https://schema.org/InStock")
	jsonLDEqual(t, data.Find("ListItem").GetString("name"), "Главная")
}

func TestJSONLDArrayAtTheTopAndVariants(t *testing.T) {
	data := readJSONLDPage(jsonLDPage(`
[{"@context":"https://schema.org","@type":"ProductGroup","@id":"https://www.nike.com/t/air-force-1#group","name":"Air Force 1 Low Men's Shoes","productGroupID":"XVPIszaq",
"hasVariant":[{"@type":"Product","name":"Size 6","size":"6","offers":{"@type":"Offer","price":73.97,"priceCurrency":"USD"}},
{"@type":"Product","name":"Size 6.5","size":"6.5","offers":{"@type":"Offer","price":"73.97","priceCurrency":"USD","availability":"https://schema.org/OutOfStock"}}]}]`))

	jsonLDEqual(t, len(data.Items), 1)
	jsonLDEqual(t, data.Items[0].ID, "https://www.nike.com/t/air-force-1#group")
	jsonLDEqual(t, data.Items[0].Is("Product"), false)

	variants := data.FindAll("Product")
	jsonLDEqual(t, len(variants), 2)
	jsonLDEqual(t, []string{variants[0].GetString("size"), variants[1].GetString("size")}, []string{"6", "6.5"})
	jsonLDEqual(t, decimalOf(t, variants[0].GetItem("offers"), "price"), "73.97")
	jsonLDEqual(t, decimalOf(t, variants[1].GetItem("offers"), "price"), "73.97")
	jsonLDEqual(t, len(data.Items[0].GetItems("hasVariant")), 2)
	jsonLDEqual(t, data.FindByID("https://www.nike.com/t/air-force-1#group") == data.Items[0], true)
}

func TestJSONLDTrailingCommaAfterTheBlock(t *testing.T) {
	data := readJSONLDPage(`<script type="application/ld+json">
{"@context":"https://schema.org","@type":"BreadcrumbList","itemListElement":[
{"@type":"ListItem","position":1,"item":{"@id":"https://kaspi.kz/shop/","name":"Kaspi Магазин"}},
{"@type":"ListItem","position":2,"item":{"@id":"https://kaspi.kz/shop/c/smartphones%20and%20gadgets","name":"Телефоны и гаджеты"}},
{"@type":"ListItem","position":3,"item":{"@id":"https://kaspi.kz/shop/c/smartphones","name":"Смартфоны"}}]},
</script>`)

	jsonLDEqual(t, len(data.Errors), 0)
	crumbs := data.Find("BreadcrumbList").GetItems("itemListElement")
	var names, positions []string
	for _, c := range crumbs {
		// "item" has a name of its own: a crumb, not a reference to follow
		names = append(names, c.GetItem("item").GetString("name"))
		positions = append(positions, c.GetString("position"))
	}
	jsonLDEqual(t, names, []string{"Kaspi Магазин", "Телефоны и гаджеты", "Смартфоны"})
	jsonLDEqual(t, positions, []string{"1", "2", "3"})
	jsonLDEqual(t, crumbs[2].GetURL("item"), "https://kaspi.kz/shop/c/smartphones")
}

func TestJSONLDRelativeAddressesAreMadeAbsolute(t *testing.T) {
	const block = `{"@context":"https://schema.org","@type":"BreadcrumbList","itemListElement":[
{"@type":"ListItem","position":1,"name":"Главная","item":"/"},
{"@type":"ListItem","position":2,"name":"Электроника","item":"/c/el"},
{"@type":"ListItem","position":3,"item":{"@id":"/c/phones","name":"Смартфоны"}}]}`
	crumbs := readJSONLDPage(jsonLDPage(block), "https://shop.example.com/p/iphone-16").Find("BreadcrumbList").GetItems("itemListElement")
	var urls []string
	for _, c := range crumbs {
		urls = append(urls, c.GetURL("item"))
	}
	jsonLDEqual(t, urls, []string{"https://shop.example.com/", "https://shop.example.com/c/el", "https://shop.example.com/c/phones"})

	// without the address of the page they stay as written
	crumbs = readJSONLDPage(jsonLDPage(block)).Find("BreadcrumbList").GetItems("itemListElement")
	jsonLDEqual(t, crumbs[1].GetURL("item"), "/c/el")
}

func TestJSONLDImagesAsStringsArraysAndObjects(t *testing.T) {
	product := readJSONLDPage(jsonLDPage(`{"@type":"Product","name":"x",
 "image":["/i/1.jpg",{"@type":"ImageObject","url":"https://cdn.example.com/2.jpg"},{"@type":"ImageObject","contentUrl":"3.jpg"}],
 "logo":{"@type":"ImageObject","url":"/logo.png"}}`), "https://example.com/p/1").Items[0]

	jsonLDEqual(t, product.GetURL("image"), "https://example.com/i/1.jpg")
	jsonLDEqual(t, product.GetURLs("image"), []string{"https://example.com/i/1.jpg", "https://cdn.example.com/2.jpg", "https://example.com/p/3.jpg"})
	jsonLDEqual(t, product.GetURL("logo"), "https://example.com/logo.png")
	jsonLDEqual(t, product.GetURL("video"), "")
	jsonLDEqual(t, len(product.GetURLs("video")), 0)
}

func TestJSONLDHTMLEntitiesInStringsAreDecoded(t *testing.T) {
	product := readJSONLDPage(jsonLDPage(`{"@type":"Product","name":"Сметана 15%, 250&nbsp;г","brand":"Tom &amp; Jerry","description":"AT&T  "}`)).Items[0]
	jsonLDEqual(t, product.GetString("name"), "Сметана 15%, 250\u00a0г")
	jsonLDEqual(t, product.GetString("brand"), "Tom & Jerry")
	jsonLDEqual(t, product.GetString("description"), "AT&T")
	// the value itself is as the page wrote it
	jsonLDEqual(t, product.Value.Get("brand").Text, "Tom &amp; Jerry")
}

func TestJSONLDReferencesByIDAreFollowed(t *testing.T) {
	data := readJSONLDPage(jsonLDPage(`{"@context":"https://schema.org","@graph":[
 {"@type":"WebPage","@id":"https://example.com/p/#webpage","name":"Page","breadcrumb":{"@id":"https://example.com/p/#breadcrumb"},"isPartOf":{"@id":"https://example.com/#website"}},
 {"@type":"BreadcrumbList","@id":"https://example.com/p/#breadcrumb","itemListElement":[{"@type":"ListItem","position":1,"name":"Home"}]},
 {"@type":"WebSite","@id":"https://example.com/#website","name":"Example","publisher":{"@id":"https://example.com/#org"}},
 {"@type":"Organization","@id":"https://example.com/#org","name":"Example Inc.","logo":{"@type":"ImageObject","@id":"https://example.com/#logo","url":"https://example.com/logo.png"}}]}`))

	page := data.Find("WebPage")
	jsonLDEqual(t, page.GetItem("breadcrumb") == data.Find("BreadcrumbList"), true)
	jsonLDEqual(t, page.GetItem("isPartOf").GetItem("publisher").GetString("name"), "Example Inc.")
	// an id that is nowhere on the page: the reference itself
	missing := readJSONLDPage(jsonLDPage(`{"@type":"WebPage","breadcrumb":{"@id":"#none"}}`)).Items[0].GetItem("breadcrumb")
	jsonLDEqual(t, missing.ID, "#none")
	jsonLDEqual(t, len(missing.Types), 0)
	// nested items are found by id too; references are not items
	jsonLDEqual(t, data.FindByID("https://example.com/#logo").GetURL("url"), "https://example.com/logo.png")
	jsonLDEqual(t, data.FindByID("https://example.com/p/#breadcrumb").Is("BreadcrumbList"), true)
	jsonLDEqual(t, data.FindByID("#none") == nil, true)
}

func TestJSONLDGetURLOfAReferenceIsTheAddressOfTheItem(t *testing.T) {
	data := readJSONLDPage(jsonLDPage(`{"@context":"https://schema.org","@graph":[
 {"@type":"Article","@id":"https://example.com/p/#article","image":{"@id":"https://example.com/p/#primaryimage"},"thumbnailUrl":"https://example.com/t.jpg"},
 {"@type":"ImageObject","@id":"https://example.com/p/#primaryimage","url":"https://example.com/photo.jpg","contentUrl":"https://example.com/photo.jpg"}]}`))

	article := data.Find("Article")
	jsonLDEqual(t, article.GetURL("image"), "https://example.com/photo.jpg")
	jsonLDEqual(t, article.GetURLs("image"), []string{"https://example.com/photo.jpg"})
	// an id that is nowhere on the page: the id itself, as before
	jsonLDEqual(t, readJSONLDPage(jsonLDPage(`{"@type":"Article","image":{"@id":"https://example.com/#none"}}`)).Items[0].GetURL("image"), "https://example.com/#none")
}

func TestJSONLDBlocksOfThePageInOrderWithPositions(t *testing.T) {
	const first = `<script type="application/ld+json">{"@type":"Organization","name":"A"}</script>`
	const second = `<script type="application/ld+json">[{"@type":"WebSite"},{"@type":"Product","name":"B"}]</script>`
	html := "<html><head><title>t</title>" + first + `<script>var x = {"@type":"Product"};</script>` +
		`<script type="application/json">{"@type":"Product"}</script></head><body><p>text</p>` + second + "</body></html>"

	data := readJSONLDPage(html)
	jsonLDEqual(t, firstTypes(data.Items), []string{"Organization", "WebSite", "Product"})
	jsonLDEqual(t, data.Items[0].Position, strings.Index(html, first))
	jsonLDEqual(t, data.Items[1].Position, strings.Index(html, second))
	jsonLDEqual(t, data.Items[2].Position, data.Items[1].Position)
}

func TestJSONLDTypeAttributeVariants(t *testing.T) {
	for _, typ := range []string{"application/ld+json", "APPLICATION/LD+JSON", " application/ld+json ", "application/ld+json; charset=utf-8"} {
		jsonLDEqual(t, len(readJSONLDPage(`<script type="`+typ+`">{"@type":"Thing"}</script>`).Items), 1, typ)
	}
	// only ASCII letters match in any case: the Kelvin sign is no 'k', 'ſ' no 's'
	for _, typ := range []string{"application/json", "text/javascript", "application/ld+json2", "", "appliCation/ld+jſon"} {
		jsonLDEqual(t, len(readJSONLDPage(`<script type="`+typ+`">{"@type":"Thing"}</script>`).Items), 0, typ)
	}
	jsonLDEqual(t, len(readJSONLDPage(`<script>{"@type":"Thing"}</script>`).Items), 0)
}

func TestJSONLDTypes(t *testing.T) {
	item := readJSONLDPage(jsonLDPage(`{"@type":["http://schema.org/Product","schema:Thing","https://example.com/vocab/Widget",""," "]}`)).Items[0]
	jsonLDEqual(t, item.Types, []string{"Product", "Thing", "https://example.com/vocab/Widget"})
	jsonLDEqual(t, item.Is("thing"), true)
	jsonLDEqual(t, item.String(), "Product, Thing, https://example.com/vocab/Widget")

	untyped := readJSONLDPage(jsonLDPage(`{"name":"no type"}`)).Items[0]
	jsonLDEqual(t, len(untyped.Types), 0)
	jsonLDEqual(t, untyped.GetString("name"), "no type")

	// FindAll compares the whole type
	data := readJSONLDPage(jsonLDPage(`{"@type":"NewsArticle","author":{"@type":"Person","name":"A"}}`))
	jsonLDEqual(t, data.Find("Article") == nil, true)
	jsonLDEqual(t, data.Find("person").GetString("name"), "A")

	// the case of letters outside ASCII is ignored too, as OrdinalIgnoreCase does
	jsonLDEqual(t, readJSONLDPage(jsonLDPage(`{"@type":"Товар"}`)).Find("ТОВАР") != nil, true)
}

func TestJSONLDContextOnlyIsNoItem(t *testing.T) {
	data := readJSONLDPage(jsonLDPage(`{"@context":"https://schema.org"}`, `{"@context":"https://schema.org","@graph":[]}`, "[]", "{}", "42", `"text"`))
	jsonLDEqual(t, len(data.Items), 0)
	jsonLDEqual(t, len(data.Errors), 0)
	jsonLDEqual(t, len(readJSONLDPage(`<script type="application/ld+json"></script><script type="application/ld+json">  </script>`).Items), 0)
}

func TestJSONLDGraphRootWithATypeOfItsOwnIsAnItemToo(t *testing.T) {
	data := readJSONLDPage(jsonLDPage(`{"@type":"WebPage","name":"page","@graph":[{"@type":"Product","name":"p"}]}`))
	jsonLDEqual(t, firstTypes(data.Items), []string{"WebPage", "Product"})
	jsonLDEqual(t, len(data.FindAll("Product")), 1, "the graph is not walked twice")
}

// ----- mistakes put right -----

func TestJSONLDRawLineBreaksAndTabsInStrings(t *testing.T) {
	data := readJSONLDPage(jsonLDPage("{\"@type\":\"Product\",\"name\":\"Line one\nline two\",\"description\":\"a\tb\r\nc\u0001\"}"))
	jsonLDEqual(t, len(data.Errors), 0)
	jsonLDEqual(t, data.Items[0].GetString("name"), "Line one\nline two")
	jsonLDEqual(t, data.Items[0].GetString("description"), "a\tb\r\nc\u0001")
}

func TestJSONLDBadEscapesInStrings(t *testing.T) {
	item := readJSONLDPage(jsonLDPage(`{"@type":"Product","name":"Men\'s shoes","sku":"A\B\x","ok":"A\"\\\/","half":"\u12"}`)).Items[0]
	jsonLDEqual(t, item.GetString("name"), "Men's shoes")
	jsonLDEqual(t, item.GetString("sku"), `A\B\x`)
	jsonLDEqual(t, item.GetString("ok"), `A"\/`)
	jsonLDEqual(t, item.GetString("half"), `\u12`)
}

func TestJSONLDWrappersCommentsAndTrailingCommas(t *testing.T) {
	for _, block := range []string{
		`<![CDATA[{"@type":"Thing","name":"a"}]]>`,
		"//<![CDATA[\n{\"@type\":\"Thing\",\"name\":\"a\"}\n//]]>",
		`<!--{"@type":"Thing","name":"a"}-->`,
		`{"@type":"Thing","name":"a"};`,
		` {"@type":"Thing","name":"a",} ; `,
		"/* made by a plugin */ {\"@type\":\"Thing\", // a comment\n  \"name\":\"a\"}",
		`[{"@type":"Thing","name":"a"},]`,
	} {
		data := readJSONLDPage(jsonLDPage(block))
		jsonLDEqual(t, len(data.Errors), 0, block)
		jsonLDEqual(t, len(data.Items), 1, block)
		if len(data.Items) == 1 {
			jsonLDEqual(t, data.Items[0].GetString("name"), "a", block)
		}
	}
}

func TestJSONLDSeveralObjectsInOneBlock(t *testing.T) {
	for _, block := range []string{
		`{"@type":"Organization"}{"@type":"Product"}`,
		`{"@type":"Organization"} {"@type":"Product"}`,
		`{"@type":"Organization"},{"@type":"Product"}`,
		"{\"@type\":\"Organization\",\"name\":\"a\nb\"},\n{\"@type\":\"Product\"}",
	} {
		data := readJSONLDPage(jsonLDPage(block))
		jsonLDEqual(t, len(data.Errors), 0, block)
		jsonLDEqual(t, firstTypes(data.Items), []string{"Organization", "Product"}, block)
	}
}

func TestJSONLDBlockEscapedAsHTML(t *testing.T) {
	data := readJSONLDPage(jsonLDPage(`{&quot;@type&quot;:&quot;Product&quot;,&quot;name&quot;:&quot;Tom &amp;amp; Jerry&quot;}`, "{&#34;@type&#34;:&#34;Thing&#34;}"))
	jsonLDEqual(t, len(data.Errors), 0)
	jsonLDEqual(t, data.Find("Product").GetString("name"), "Tom & Jerry")
	jsonLDEqual(t, data.Find("Thing") != nil, true)

	// mangled beyond that (seen on a page of the Telegraph): an error
	jsonLDEqual(t, len(readJSONLDPage(jsonLDPage("{ & #34;@type&# 34;: & #34;Thing&# 34;}")).Errors), 1)
}

func TestJSONLDBrokenBlockIsAnErrorAndTheOthersAreRead(t *testing.T) {
	html := jsonLDPage(`{"@type":"Organization","name":"A"}`, `{"@type":"Product","name":"B" "price":1}`, "undefined", `{"@type":"Thing"}`)
	data := readJSONLDPage(html)

	jsonLDEqual(t, firstTypes(data.Items), []string{"Organization", "Thing"})
	jsonLDEqual(t, len(data.Errors), 2)
	var scripts []int
	for i := strings.Index(html, "<script"); i >= 0; {
		scripts = append(scripts, i)
		next := strings.Index(html[i+1:], "<script")
		if next < 0 {
			break
		}
		i += 1 + next
	}
	var positions []int
	for _, e := range data.Errors {
		jsonLDEqual(t, e.Source, SourceJSONLD)
		jsonLDEqual(t, e.Message != "", true)
		positions = append(positions, e.Position)
	}
	jsonLDEqual(t, positions, []int{scripts[1], scripts[2]})
	jsonLDEqual(t, strings.HasPrefix(data.Errors[0].String(), "JsonLd at "), true)

	// what was read before the mistake is kept
	data = readJSONLDPage(jsonLDPage(`{"@type":"Organization"}{"@type":"Product" "name":"x"}`))
	jsonLDEqual(t, firstTypes(data.Items), []string{"Organization"})
	jsonLDEqual(t, len(data.Errors), 1)
}

func TestJSONLDHostileBlocksDoNotPanicOrHang(t *testing.T) {
	start := time.Now()
	blocks := []string{
		strings.Repeat("[", 100_000),
		strings.Repeat(`{"a":`, 70) + "1" + strings.Repeat("}", 70),
		`{"a":"` + strings.Repeat(`\`, 99_999) + `"}`,
		`"` + strings.Repeat("x", 1_000_000),
		strings.Repeat("{", 50_000) + strings.Repeat("}", 50_000),
		strings.Repeat("[", 7) + `{"@type":"Deep"}` + strings.Repeat("]", 7),
	}
	data := readJSONLDPage(jsonLDPage(blocks...))
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Errorf("took %v", elapsed)
	}
	jsonLDEqual(t, firstTypes(data.Items), []string{"Deep"})
	jsonLDEqual(t, len(data.Errors), 5)

	// deep but legal: found within the limits, not walked past them
	deep := readJSONLDPage(jsonLDPage(strings.Repeat(`{"a":`, 60) + `{"@type":"Thing"}` + strings.Repeat("}", 60)))
	jsonLDEqual(t, len(deep.Errors), 0)
	jsonLDEqual(t, len(deep.FindAll("Thing")), 1)

	// the limits of the reader: 64 levels, one more is an error
	jsonLDEqual(t, len(readJSONLDPage(jsonLDPage(strings.Repeat("[", 64)+strings.Repeat("]", 64))).Errors), 0)
	jsonLDEqual(t, len(readJSONLDPage(jsonLDPage(strings.Repeat("[", 65)+strings.Repeat("]", 65))).Errors), 1)
}

// ----- values -----

func TestJSONLDStringsFromAnyValue(t *testing.T) {
	item := readJSONLDPage(jsonLDPage(`{"@type":"Thing","s":"  a  ","n":1.50,"t":true,"f":false,"z":null,"e":"","w":"   ","arr":["", "first", "second"],
 "nums":[1, "2", null, {"@value":"3"}, {"x":1}, [4]],"v":{"@value":"value","@language":"ru"},"o":{"name":"x"}}`)).Items[0]

	jsonLDEqual(t, item.GetString("s"), "a")
	jsonLDEqual(t, item.GetString("n"), "1.50")
	jsonLDEqual(t, item.GetString("t"), "true")
	jsonLDEqual(t, item.GetString("f"), "false")
	jsonLDEqual(t, item.GetString("z"), "")
	jsonLDEqual(t, item.GetString("e"), "")
	jsonLDEqual(t, item.GetString("w"), "")
	jsonLDEqual(t, item.GetString("arr"), "first")
	jsonLDEqual(t, item.GetStrings("arr"), []string{"first", "second"})
	jsonLDEqual(t, item.GetStrings("nums"), []string{"1", "2", "3", "4"})
	jsonLDEqual(t, item.GetStrings("s"), []string{"a"})
	jsonLDEqual(t, len(item.GetStrings("missing")), 0)
	jsonLDEqual(t, item.GetString("v"), "value")
	jsonLDEqual(t, item.GetString("o"), "")
	jsonLDEqual(t, item.GetString("missing"), "")
	jsonLDEqual(t, item.Has("z"), true)
	jsonLDEqual(t, item.Has("missing"), false)
	jsonLDEqual(t, len(item.GetItems("s")), 0)
	jsonLDEqual(t, len(item.GetItems("o")), 1)
	jsonLDEqual(t, len(item.GetItems("nums")), 2)
	jsonLDEqual(t, item.GetItem("missing") == nil, true)
}

func TestJSONLDNumbers(t *testing.T) {
	item := readJSONLDPage(jsonLDPage(`{"@type":"Offer","a":2599000,"b":"86.99","c":"1 990","d":"1 990,50","e":"1,990.50","f":"1.990,50","g":"1,990","h":"12,5",
 "i":"1,000,000","j":"1.000.000","k":"-5","l":"$86.99","m":"","n":"abc","o":["", "7"],"p":{"@value":"8.5"},"q":true,"r":"1'990","s":"+3","t":1e3,"u":"0.0",
 "v":1.50,"w":1e29,"x":79228162514264337593543950335,"y":"0.00000000000000000000000000005","z":-0.0}`)).Items[0]

	for property, want := range map[string]string{
		"a": "2599000", "b": "86.99", "c": "1990", "d": "1990.50", "e": "1990.50", "f": "1990.50", "g": "1990", "h": "12.5",
		"i": "1000000", "j": "1000000", "k": "-5", "l": "<none>", "m": "<none>", "n": "<none>", "o": "7", "p": "8.5", "q": "<none>",
		"r": "1990", "s": "3", "t": "1000", "u": "0.0", "missing": "<none>",
		// as .NET's decimal: the scale kept, at most about 7.9e28 and 28 places, rounded to even
		"v": "1.50", "w": "<none>", "x": "79228162514264337593543950335", "y": "0.0000000000000000000000000000", "z": "0.0",
	} {
		jsonLDEqual(t, decimalOf(t, item, property), want, property)
	}
}

func TestParseDecimalAsDotNet(t *testing.T) {
	// checked against decimal.TryParse and JsonElement.TryGetDecimal of .NET 10
	for _, c := range []struct {
		in       string
		exponent bool
		want     string
	}{
		{"2901943141571090860228814622.45", false, "2901943141571090860228814622.4"},
		{"2901943141571090860228814622.45", true, "2901943141571090860228814622.5"},
		{"8.8002715968233135017892610485", true, "8.800271596823313501789261048"},
		{"0.088061214175534383973247079805000e2", true, "8.806121417553438397324707981"},
		{"1.0000000000000000000000000000000", false, "1.0000000000000000000000000000"},
		{"79228162514264337593543950336", false, ""},
		{"-0.65e-27", true, "-0.0000000000000000000000000006"},
		{"5.", false, "5"},
		{".5", false, "0.5"},
		{"-", false, ""},
		{"1e400", true, ""},
		{"1e-400", true, "0.0000000000000000000000000000"},
	} {
		got, ok := parseDecimal(c.in, c.exponent)
		if !ok {
			got = ""
		}
		jsonLDEqual(t, got, c.want, c.in, c.exponent)
	}
}

// ----- the document and the package -----

func TestJSONLDNilDocumentIsEmpty(t *testing.T) {
	var doc *Document
	data := doc.JSONLD()
	jsonLDEqual(t, len(data.Items), 0)
	jsonLDEqual(t, len(data.Errors), 0)
	jsonLDEqual(t, data.Find("Product") == nil, true)
	jsonLDEqual(t, data.FindByID("x") == nil, true)
	jsonLDEqual(t, len(readJSONLDPage("").Items), 0)
	jsonLDEqual(t, len(readJSONLDPage("<p>no data</p>").Items), 0)
	var nilData *StructuredData
	jsonLDEqual(t, nilData.Find("x") == nil, true)
	var nilItem *StructuredItem
	jsonLDEqual(t, nilItem.GetString("x"), "")
	jsonLDEqual(t, nilItem.GetItem("x") == nil, true)
}

func TestReadJSONLDIsJSONLDOfTheParsedPage(t *testing.T) {
	const url = "https://example.com/p/1"
	html := jsonLDPage(`{"@type":"Product","name":"X","image":"/1.jpg","offers":{"@type":"Offer","price":"10"}}`)
	data := ReadJSONLD(html, url)
	jsonLDEqual(t, data.Items[0].Value.String(), ParseWithURL(html, url).JSONLD().Items[0].Value.String())
	jsonLDEqual(t, data.Find("Product").GetURL("image"), "https://example.com/1.jpg")
	jsonLDEqual(t, decimalOf(t, data.Find("Offer"), "price"), "10")
	jsonLDEqual(t, len(ReadJSONLD("", "").Items), 0)
}

func TestJSONLDNonASCIIAndSurrogates(t *testing.T) {
	item := readJSONLDPage(jsonLDPage("{\"@type\":\"Thing\",\"name\":\"Ёлка 🎄 \\ud83c\\udf84\",\"bad\":\"\uFFFDx\",\"lone\":\"\\ud83cx\"}")).Items[0]
	jsonLDEqual(t, item.GetString("name"), "Ёлка 🎄 🎄")
	jsonLDEqual(t, item.GetString("bad"), "\uFFFDx")
	// .NET throws on a lone surrogate written as an escape; here it is U+FFFD
	jsonLDEqual(t, item.GetString("lone"), "\uFFFDx")
}

func TestJSONValueKeepsOrderRepeatsAndNumberText(t *testing.T) {
	item := readJSONLDPage(jsonLDPage(`{"@type":"T", "b":1.50e0, /* c */ "a":[true,false,null,"x\"\u00e9\n"], "b":-0 ,}`)).Items[0]
	jsonLDEqual(t, item.Value.String(), `{"@type":"T","b":1.50e0,"a":[true,false,null,"x\"é\n"],"b":-0}`)
	jsonLDEqual(t, item.GetString("b"), "-0") // the last one, as System.Text.Json
	data, err := item.Value.MarshalJSON()
	jsonLDEqual(t, string(data), item.Value.String())
	jsonLDEqual(t, err, nil)
}

func TestJSONLDPagesOfTheRepository(t *testing.T) {
	files, _ := filepath.Glob("testdata/*/*.html")
	more, _ := filepath.Glob("testdata/*/*/*.html")
	for _, file := range append(files, more...) {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range Parse(string(source)).JSONLD().Items {
			if item.Value.Kind != JSONObject {
				t.Errorf("%s: an item that is not an object", file)
			}
		}
	}
}
