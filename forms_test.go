package fasthtmlparser

import (
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"
)

// The cases of the .NET FormTests and the Attributes tests of CoreApiTests.

func showFields(fs Fields) string {
	parts := make([]string, len(fs))
	for i, f := range fs {
		parts[i] = f.Name + "=" + f.Value
	}
	return strings.Join(parts, " ")
}

func TestAttributesAllInSourceOrder(t *testing.T) {
	doc := Parse(`<A HREF="/x?a=1&amp;b=2" Data-Id=5 title='It&#39;s' disabled ID=1 id=2 empty="">x</A>`)
	attributes := doc.Find(By(TagA)).Attributes()

	var names, values []string
	for _, a := range attributes {
		names = append(names, a.Name)
		values = append(values, a.Value)
	}
	if want := []string{"href", "data-id", "title", "disabled", "id", "empty"}; !reflect.DeepEqual(names, want) {
		t.Errorf("names %q, want %q", names, want)
	}
	if want := []string{"/x?a=1&b=2", "5", "It's", "", "1", ""}; !reflect.DeepEqual(values, want) {
		t.Errorf("values %q, want %q", values, want)
	}
	if got := attributes[0].Body(); got != "/x?a=1&amp;b=2" {
		t.Errorf("body %q", got)
	}
	if attributes[3].HasValue() || !attributes[5].HasValue() {
		t.Error("HasValue")
	}
	if got := attributes[1].String() + " " + attributes[3].String(); got != `data-id="5" disabled` {
		t.Errorf("String %q", got)
	}
	if (Attribute{}).HasValue() || (Attribute{}).Body() != "" {
		t.Error("zero Attribute")
	}
}

func TestAttributesEmptyForNonElements(t *testing.T) {
	doc := Parse("<!DOCTYPE html><!-- <b id=1> --><p>x</p>")
	for _, n := range []*Node{doc.Find(By(TagDoctype)), doc.Find(By(TagComment)), doc.Find(By(TagP)), nil} {
		if got := n.Attributes(); len(got) != 0 {
			t.Errorf("<%s>: %v", n.Name(), got)
		}
	}
}

func TestFormActionMethodEnctype(t *testing.T) {
	doc := ParseWithURL(`
<form id="f" action="/login?next=%2F&amp;x=1" method="POST"><input name="a" value="1"></form>
<form><input name="b"></form>`, "https://example.com/account/page")

	forms := doc.Forms()
	if len(forms) != 2 {
		t.Fatalf("%d forms", len(forms))
	}
	check := func(what, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s: %q, want %q", what, got, want)
		}
	}
	check("action 0", forms[0].Action(), "https://example.com/login?next=%2F&x=1")
	check("method 0", forms[0].Method(), "post")
	check("enctype 0", forms[0].Enctype(), "application/x-www-form-urlencoded")
	check("action 1", forms[1].Action(), "https://example.com/account/page")
	check("method 1", forms[1].Method(), "get")
	check("string", forms[0].String(), "POST https://example.com/login?next=%2F&x=1")

	// a control gives its form
	if doc.Find(By(TagInput)).Form().Node() != forms[0].Node() {
		t.Error("the form of the input")
	}
	if doc.Find(By(TagBody)).Form() != nil {
		t.Error("<body> has a form")
	}
	var none *Node
	if none.Form() != nil || none.Form().Fields(nil) != nil || none.Form().Action() != "" {
		t.Error("nil")
	}
	if len(doc.Find(By(TagForm)).Forms()) != 0 || len(Parse("<div><form></form></div>").Find(By(TagDiv)).Forms()) != 1 {
		t.Error("Node.Forms")
	}
}

func TestFieldsAspNetPostback(t *testing.T) {
	doc := ParseWithURL(`
<form method="post" action="./Default.aspx" id="form1">
  <input type="hidden" name="__VIEWSTATE" id="__VIEWSTATE" value="/wEPDwUK&#43;LTk=" />
  <input type="hidden" name="__EVENTVALIDATION" value="abc" />
  <input type="text" name="txtSearch" value="phone" />
  <input type="submit" name="btnSearch" value="Search" />
  <input type="submit" name="btnClear" value="Clear" />
</form>`, "https://example.com/app/Default.aspx")

	form := doc.Find(By(TagForm)).Form()
	if got, want := showFields(form.Fields(nil)), "__VIEWSTATE=/wEPDwUK+LTk= __EVENTVALIDATION=abc txtSearch=phone"; got != want {
		t.Errorf("%q, want %q", got, want)
	}

	button := doc.Find(By(TagInput).Attr("name", "btnSearch"))
	fields := form.Fields(button)
	if got, want := showFields(fields), "__VIEWSTATE=/wEPDwUK+LTk= __EVENTVALIDATION=abc txtSearch=phone btnSearch=Search"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	if got, want := fields.Encode(), "__VIEWSTATE=%2FwEPDwUK%2BLTk%3D&__EVENTVALIDATION=abc&txtSearch=phone&btnSearch=Search"; got != want {
		t.Errorf("Encode %q, want %q", got, want)
	}
	if got := fields.Values(); !reflect.DeepEqual(got, url.Values{
		"__VIEWSTATE": {"/wEPDwUK+LTk="}, "__EVENTVALIDATION": {"abc"}, "txtSearch": {"phone"}, "btnSearch": {"Search"},
	}) {
		t.Errorf("Values %v", got)
	}
}

func TestFieldsRules(t *testing.T) {
	doc := Parse(`
<form id="f">
  <input name="noValue"><input value="no name"><input name="off" disabled value="x">
  <input type="checkbox" name="c1" checked><input type="checkbox" name="c2" value="yes" checked>
  <input type="checkbox" name="c3" value="no">
  <input type="radio" name="r" value="1" checked><input type="radio" name="r" value="2" checked>
  <select name="s1"><option disabled>a<option value="b">B</select>
  <select name="s2"><option>a<option selected>  b  c  <option selected>d</select>
  <select name="s3" multiple><option selected>a<option>b<option selected value="c">C</select>
  <select name="s4" size="3"><option>a</select>
  <select name="s5"><optgroup disabled><option selected>a</optgroup></select>
  <textarea name="t">
line1
line2 &amp; more</textarea>
  <fieldset disabled><legend><input name="inLegend" value="1"></legend><input name="inFieldset" value="2"></fieldset>
  <input type="file" name="file"><input type="reset" name="reset"><button name="b">B</button>
</form>
<input name="outside" value="o" form="f"><input name="other" value="x" form="missing">`)

	got := showFields(doc.Find(By(TagForm)).Form().Fields(nil))
	if want := "noValue= c1=on c2=yes r=2 s1=b s2=d s3=a s3=c t=line1\r\nline2 & more inLegend=1 outside=o"; got != want {
		t.Errorf("%q\nwant %q", got, want)
	}
}

func formFields(html string) string {
	return showFields(Parse(html).Find(By(TagForm)).Form().Fields(nil))
}

// Where AngleSharp 1.x differs from the HTML standard and browsers (the .NET tests check these against the standard).
func TestFieldsAsTheStandardSays(t *testing.T) {
	cases := [][2]string{
		// value sanitization: text fields drop line breaks; email and url also trim whitespace
		{`<form><input type="email" name="e" value="  a@b.c  "><input type="url" name="u" value=" http://x/ "><input name="t" value="a&#10;b"></form>`,
			"e=a@b.c u=http://x/ t=ab"},
		// line breaks are sent as CR LF in every value, not only in a textarea
		{`<form><input type="hidden" name="h" value="l1&#10;l2"></form>`, "h=l1\r\nl2"},
		// a control outside the form with form="id" belongs to it
		{`<form id="f"><input name="in" value="1"></form><input name="out" value="2" form="f"><textarea name="ta" form="f">x</textarea>`,
			"in=1 out=2 ta=x"},
		// an empty name is left out; so is an <input type=button>, which is never a submitter
		{`<form><input name="" value="nameless"><input type="button" name="x" value="X"><input name="n" value="5"></form>`, "n=5"},
	}
	for _, c := range cases {
		if got := formFields(c[0]); got != c[1] {
			t.Errorf("%s\n  got  %q\n  want %q", c[0], got, c[1])
		}
	}
}

// The snippets the .NET tests compare with AngleSharp's form submission; the results here are AngleSharp's.
func TestFieldsSnippets(t *testing.T) {
	cases := []struct {
		html, fields string
		bySubmitter  []string // Fields(submitter) for each button, input type=submit and input type=image in order
	}{
		{`<form method="post"><input name="a" value="1"><input type="hidden" name="h" value="x&amp;y"><input name="sp" value="a b+c"></form>`,
			"a=1 h=x&y sp=a b+c", nil},
		{`<form method="post"><input type="checkbox" name="c" checked><input type="checkbox" name="c" value="2" checked><input type="checkbox" name="d"></form>`,
			"c=on c=2", nil},
		{`<form method="post"><input type="radio" name="r" value="1" checked><input type="radio" name="r" value="2"><input type="radio" name="q" value="x" checked><input type="radio" name="q" value="y" checked></form>`,
			"r=1 q=y", nil},
		{`<form method="post"><select name="s"><option>one<option>two</select><select name="t"><option value="1">x<option value="2" selected>y</select></form>`,
			"s=one t=2", nil},
		{`<form method="post"><select name="m" multiple><option selected>a<option>b<option selected>c</select><select name="e"></select></form>`,
			"m=a m=c", nil},
		{`<form method="post"><select name="d"><option disabled>a<option>b</select><select name="g"><optgroup label="x" disabled><option>a</optgroup><option>b</select></form>`,
			"d=b g=b", nil},
		{`<form method="post"><select name="z" size="4"><option>a<option>b</select><select name="w"><option selected disabled>a<option>b</select></form>`,
			"", nil},
		{"<form method=\"post\"><textarea name=\"t\">  first&lt;b&gt;</textarea><textarea name=\"u\">\nx\r\ny</textarea></form>",
			"t=  first<b> u=x\r\ny", nil},
		{`<form method="post"><fieldset disabled><input name="a" value="1"><legend><input name="b" value="2"></legend></fieldset><fieldset><input name="c" disabled value="3"><input name="d" value="4"></fieldset></form>`,
			"b=2 d=4", nil},
		{`<form method="post"><fieldset disabled><legend>t</legend><legend><input name="second" value="1"></legend></fieldset></form>`,
			"", nil},
		{`<form method="post"><input name="a" value="1" form="nowhere"><input name="b" value="2"></form>`,
			"b=2", nil},
		{`<form method="post"><input type="submit" name="s" value="Go"><input type="image" name="i"><input type="file" name="f"><button name="b" value="v">B</button><input type="reset" name="r" value="R"></form>`,
			"", []string{"s=Go", "i.x=0 i.y=0", "b=v"}},
		{`<form method="post"><input type="weird" name="w" value="v"><input name="ünï" value="значение"><input type="number" name="n" value="5"></form>`,
			"w=v ünï=значение n=5", nil},
	}
	for _, c := range cases {
		doc := ParseWithURL("<!DOCTYPE html><html><body>"+c.html+"</body></html>", "https://example.com/")
		form := doc.Find(By(TagForm)).Form()
		if got := showFields(form.Fields(nil)); got != c.fields {
			t.Errorf("%s\n  got  %q\n  want %q", c.html, got, c.fields)
		}
		var buttons []*Node
		for _, n := range form.Controls() {
			if typ := inputType(n); n.key == int16(TagButton) || typ == "submit" || typ == "image" {
				buttons = append(buttons, n)
			}
		}
		if len(buttons) != len(c.bySubmitter) {
			t.Errorf("%s: %d buttons", c.html, len(buttons))
			continue
		}
		for i, b := range buttons {
			if got := showFields(b.Form().Fields(b)); got != c.bySubmitter[i] {
				t.Errorf("%s, submitter %d\n  got  %q\n  want %q", c.html, i, got, c.bySubmitter[i])
			}
		}
	}
}

func TestFieldsLoginPage(t *testing.T) {
	html, err := os.ReadFile("testdata/quotes/login.html")
	if err != nil {
		t.Skip(err)
	}
	fields := ParseWithURL(string(html), "https://quotes.toscrape.com/login").Find(By(TagForm)).Form().Fields(nil)
	if len(fields) != 3 || fields[0].Name != "csrf_token" || len(fields[0].Value) <= 10 ||
		fields[1] != (Field{"username", ""}) || fields[2] != (Field{"password", ""}) {
		t.Errorf("%q", fields)
	}
}

func TestFieldsEncode_AsABrowser(t *testing.T) {
	fields := Fields{{Name: "q a*", Value: "x~y-z._ é&=+/"}}
	if got, want := fields.Encode(), "q+a*=x%7Ey-z._+%C3%A9%26%3D%2B%2F"; got != want {
		t.Errorf("Encode %q, want %q", got, want)
	}
}
