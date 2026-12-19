package fasthtmlparser

import (
	"net/url"
	"strconv"
	"strings"
)

// Form is a <form> and what a browser would send when it is submitted: Action, Method, Enctype and the Fields.
// Get one with Node.Form or Document.Forms. Every method accepts a nil receiver.
type Form struct {
	node *Node
}

// Field is a name / value pair a form sends.
type Field struct {
	Name, Value string
}

// Fields are the pairs a form sends, in document order.
type Fields []Field

// Values returns the fields as url.Values: the values of each name keep their order, the order of the names is lost.
func (fs Fields) Values() url.Values {
	values := make(url.Values, len(fs))
	for _, f := range fs {
		values[f.Name] = append(values[f.Name], f.Value)
	}
	return values
}

// Encode returns the fields as an application/x-www-form-urlencoded body ("a=1&b=x+y"), in their order
// (url.Values.Encode sorts them by name), encoded as a browser does (WHATWG): ASCII letters, digits and "*-._"
// stay, a space is '+', every other byte is %XX. url.QueryEscape differs only in keeping '~' and escaping '*'.
func (fs Fields) Encode() string {
	var b strings.Builder
	for i, f := range fs {
		if i > 0 {
			b.WriteByte('&')
		}
		formEscape(&b, f.Name)
		b.WriteByte('=')
		formEscape(&b, f.Value)
	}
	return b.String()
}

func formEscape(b *strings.Builder, s string) {
	const hex = "0123456789ABCDEF"
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9', c == '*', c == '-', c == '.', c == '_':
			b.WriteByte(c)
		case c == ' ':
			b.WriteByte('+')
		default:
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		}
	}
}

// Form returns the form of a tag: the tag itself when it is a <form>; for a control with form="id" the form
// with that id; otherwise the nearest enclosing <form>. Nil when there is none.
func (n *Node) Form() *Form {
	if n == nil {
		return nil
	}
	if n.key == int16(TagForm) {
		return &Form{n}
	}
	if owner := formOwner(n); owner != nil {
		return &Form{owner}
	}
	return nil
}

// Forms returns all forms of the document, in document order.
func (d *Document) Forms() []*Form { return toForms(d.FindAll(By(TagForm))) }

// Forms returns the forms inside n, in document order.
func (n *Node) Forms() []*Form { return toForms(n.FindAll(By(TagForm))) }

func toForms(tags []*Node) []*Form {
	if len(tags) == 0 {
		return nil
	}
	forms := make([]*Form, len(tags))
	for i, t := range tags {
		forms[i] = &Form{t}
	}
	return forms
}

// Node returns the <form> tag.
func (f *Form) Node() *Node {
	if f == nil {
		return nil
	}
	return f.node
}

// Action returns the URL the form is sent to: the action attribute decoded and made absolute against the page URL
// (see ParseWithURL), or the page URL when the form has no action.
func (f *Form) Action() string {
	if f == nil {
		return ""
	}
	return correctLink(f.node.attrRaw(AttrAction), f.node.doc.url, f.node.doc.base)
}

// Method returns "get" (the default), "post" or "dialog".
func (f *Form) Method() string {
	if f == nil {
		return ""
	}
	switch lowerTrimmed(f.node, AttrMethod) {
	case "post":
		return "post"
	case "dialog":
		return "dialog"
	}
	return "get"
}

// Enctype returns "application/x-www-form-urlencoded" (the default), "multipart/form-data" or "text/plain".
func (f *Form) Enctype() string {
	if f == nil {
		return ""
	}
	switch lowerTrimmed(f.node, AttrEnctype) {
	case "multipart/form-data":
		return "multipart/form-data"
	case "text/plain":
		return "text/plain"
	}
	return "application/x-www-form-urlencoded"
}

// String returns the method in upper case and the action: "POST https://example.com/login".
func (f *Form) String() string {
	if f == nil {
		return ""
	}
	return strings.ToUpper(f.Method()) + " " + f.Action()
}

// Controls returns the controls of the form in document order: the input, select, textarea and button tags
// inside it, and those outside it that name it with form="id".
func (f *Form) Controls() []*Node {
	if f == nil {
		return nil
	}
	var controls []*Node
	nodes := f.node.doc.nodes
	for i := range nodes {
		if isControl(&nodes[i]) && formOwner(&nodes[i]) == f.node {
			controls = append(controls, &nodes[i])
		}
	}
	return controls
}

// Fields returns the name / value pairs a browser sends when the form is submitted, in document order.
// As in a browser:
//   - controls without a name and disabled ones (disabled, or inside <fieldset disabled>) are left out;
//   - a checkbox or radio button is sent only when checked, with its value or "on"; of the radio buttons
//     with one name only the last checked one is;
//   - a select sends its selected options; one without multiple sends its last selected option, or the first
//     option that is not disabled when none is selected; an option without a value sends its text;
//   - a textarea sends its text; line breaks are sent as CR LF;
//   - submit buttons are sent only as the submitter: pass the button that is "clicked" (an ASP.NET postback often
//     needs it), or nil; an image button sends name.x=0 and name.y=0;
//   - file inputs are left out.
func (f *Form) Fields(submitter *Node) Fields {
	controls := f.Controls()
	if len(controls) == 0 {
		return nil
	}
	fields := make(Fields, 0, len(controls))

	// radio buttons with one name: only the last checked one is checked
	var checkedRadios map[string]*Node
	for _, c := range controls {
		if c.key == int16(TagInput) && inputType(c) == "radio" && hasAttribute(c, AttrChecked) {
			if checkedRadios == nil {
				checkedRadios = map[string]*Node{}
			}
			checkedRadios[c.Attr(AttrName)] = c
		}
	}

	for _, c := range controls {
		if isDisabledControl(c) {
			continue
		}
		name := c.Attr(AttrName)

		switch Tag(c.key) {
		case TagInput:
			switch typ := inputType(c); typ {
			case "image":
				if c != submitter {
					break
				}
				if name == "" {
					fields = addField(fields, "x", "0")
					fields = addField(fields, "y", "0")
				} else {
					fields = addField(fields, name+".x", "0")
					fields = addField(fields, name+".y", "0")
				}
			case "submit":
				if c == submitter && name != "" {
					fields = addField(fields, name, c.Attr(AttrValue))
				}
			case "reset", "button", "file":
			case "checkbox", "radio":
				if name == "" || !hasAttribute(c, AttrChecked) {
					break
				}
				if typ == "radio" && checkedRadios[name] != c {
					break
				}
				value := "on"
				if hasAttribute(c, AttrValue) {
					value = c.Attr(AttrValue)
				}
				fields = addField(fields, name, value)
			default:
				if name != "" {
					fields = addField(fields, name, inputValue(c, typ))
				}
			}

		case TagButton:
			if c == submitter && name != "" && buttonType(c) == "submit" {
				fields = addField(fields, name, c.Attr(AttrValue))
			}

		case TagSelect:
			if name != "" {
				fields = addSelected(fields, c, name)
			}

		case TagTextarea:
			if name != "" {
				fields = addField(fields, name, textareaValue(c))
			}
		}
	}
	return fields
}

// formOwner returns the form owner of a tag, as a browser finds it: the form attribute first, then the nearest
// enclosing form.
func formOwner(n *Node) *Node {
	if isControl(n) && hasAttribute(n, AttrForm) {
		id := n.Attr(AttrForm)
		if id == "" {
			return nil
		}
		target := n.doc.Find(Any().ID(id))
		if target != nil && target.key == int16(TagForm) {
			return target
		}
		return nil
	}
	return n.ParentMatching(By(TagForm))
}

func isControl(n *Node) bool {
	switch Tag(n.key) {
	case TagInput, TagSelect, TagTextarea, TagButton:
		return true
	}
	return false
}

// lowerTrimmed: the decoded value of the attribute, trimmed and in lower case.
func lowerTrimmed(n *Node, attribute string) string {
	return strings.ToLower(strings.TrimSpace(n.Attr(attribute)))
}

func inputType(input *Node) string { return lowerTrimmed(input, AttrType) }

func buttonType(button *Node) string {
	switch t := lowerTrimmed(button, AttrType); t {
	case "reset", "button":
		return t
	}
	return "submit"
}

// inputValue: the value of an input as a browser sanitizes it: text fields drop line breaks, url and email also trim.
func inputValue(input *Node, typ string) string {
	value := input.Attr(AttrValue)
	switch typ {
	case "", "text", "search", "tel", "password":
		return stripLineBreaks(value)
	case "url", "email":
		return strings.Trim(stripLineBreaks(value), " \t\n\f\r")
	case "hidden", "checkbox", "radio", "number", "range", "color", "date", "month", "week", "time", "datetime-local":
		return value
	}
	// an unknown type is a text field
	return stripLineBreaks(value)
}

func stripLineBreaks(s string) string {
	if strings.IndexByte(s, '\r') < 0 && strings.IndexByte(s, '\n') < 0 {
		return s
	}
	return strings.NewReplacer("\r", "", "\n", "").Replace(s)
}

// textareaValue: the text of a textarea: character references decoded, a line break right after the start tag dropped.
func textareaValue(textarea *Node) string {
	// the content as written (Body trims it); the decoder makes line breaks LF
	if textarea.innerStart <= 0 || textarea.innerEnd <= 0 || textarea.innerEnd+1 < textarea.innerStart {
		return ""
	}
	text := decodeHTML(textarea.doc.source[textarea.innerStart:textarea.innerEnd+1], false)
	return strings.TrimPrefix(text, "\n")
}

func addSelected(fields Fields, sel *Node, name string) Fields {
	options := sel.FindAll(By(TagOption))

	if hasAttribute(sel, AttrMultiple) {
		for _, o := range options {
			if hasAttribute(o, AttrSelected) && !isDisabledOption(o) {
				fields = addField(fields, name, optionValue(o))
			}
		}
		return fields
	}

	// one option at most: the last selected one; with none, a drop-down (display size 1) selects the first enabled one
	var chosen *Node
	for _, o := range options {
		if hasAttribute(o, AttrSelected) {
			chosen = o
		}
	}
	if chosen == nil && displaySize(sel) == 1 {
		for _, o := range options {
			if !isDisabledOption(o) {
				chosen = o
				break
			}
		}
	}
	if chosen != nil && !isDisabledOption(chosen) {
		fields = addField(fields, name, optionValue(chosen))
	}
	return fields
}

func displaySize(sel *Node) int {
	size, err := strconv.ParseInt(strings.TrimSpace(sel.Attr(AttrSize)), 10, 32)
	if err != nil || size <= 0 {
		return 1
	}
	return int(size)
}

func optionValue(option *Node) string {
	if hasAttribute(option, AttrValue) {
		return option.Attr(AttrValue)
	}
	return option.Text()
}

func isDisabledOption(option *Node) bool {
	if hasAttribute(option, AttrDisabled) {
		return true
	}
	parent := option.Parent()
	return parent != nil && parent.key == int16(TagOptgroup) && hasAttribute(parent, AttrDisabled)
}

// isDisabledControl: disabled, or inside a <fieldset disabled> but not inside the first <legend> of that fieldset.
func isDisabledControl(control *Node) bool {
	if hasAttribute(control, AttrDisabled) {
		return true
	}
	child := control
	for parent := control.Parent(); parent != nil; child, parent = parent, parent.Parent() {
		if parent.key != int16(TagFieldset) || !hasAttribute(parent, AttrDisabled) {
			continue
		}
		var legend *Node
		for _, c := range parent.Children() {
			if c.key == int16(TagLegend) {
				legend = c
				break
			}
		}
		if legend != child {
			return true
		}
	}
	return false
}

// addField adds a name / value pair with line breaks as CR LF, as a browser sends them.
func addField(fields Fields, name, value string) Fields {
	return append(fields, Field{normalizeLineBreaks(name), normalizeLineBreaks(value)})
}

func normalizeLineBreaks(s string) string {
	if strings.IndexByte(s, '\r') < 0 && strings.IndexByte(s, '\n') < 0 {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.ReplaceAll(s, "\n", "\r\n")
}
