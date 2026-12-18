package fasthtmlparser

import "testing"

// The unit tests of MarkdownTests.cs (z3l.FastHtmlParser): what every kind of element gives, what is escaped,
// the options and the API. The cases are the .NET ones, with the same expected Markdown.

// markdownCases: the HTML and the Markdown of HTMLToMarkdown, by the name of the .NET test.
var markdownCases = map[string][][2]string{
	// Converts_ParagraphsAndLineBreaks
	"Converts_ParagraphsAndLineBreaks": {
		{"  lots   of\n\n spaces \r\n and\tnewlines  ", "lots of spaces and newlines"},
		{"<p>First</p><p>Second</p>", "First\n\nSecond"},
		{"<P class='a'>Upper</P><p>lower</p>", "Upper\n\nlower"},
		{"<p>a</p><p>&nbsp;</p><p>b</p>", "a\n\nb"},
		{"<div>One</div><div>Two</div><span>inline</span> <span>spans</span>", "One\n\nTwo\n\ninline spans"},
		{"Line one<br>Line two<BR/>Line three<br class='x'>Line four", "Line one  \nLine two  \nLine three  \nLine four"},
		{"a<br><br><br>b", "a\n\nb"},
		{"<p>a<br></p><p><br>b</p><br>c<br>", "a\n\nb\n\nc"},
		{"<div><div><div>deep</div></div></div><p></p><div> </div><section><article><header>H</header><footer>F</footer></article></section>", "deep\n\nH\n\nF"},
		{"<p>Text with <span>span</span><span>s</span> and <font>font</font>, <custom-el>custom</custom-el>.</p>", "Text with spans and font, custom."},
		{"one<hr>two<hr/>", "one\n\n---\n\ntwo\n\n---"},
		{"<h2>Title</h2>Body text", "## Title\n\nBody text"},
	},
	// Declarations_DoNotHideThePage
	"Declarations_DoNotHideThePage": {
		{"<?xml version=\"1.0\"?><!DOCTYPE html PUBLIC \"-//W3C//DTD XHTML 1.0 Strict//EN\" \"x\"><html><head><title>t</title></head><body><h1>Head</h1><p>a <b>b</b></p></body></html>", "# Head\n\na **b**"},
		{"<?xml version=\"1.0\"?><urlset><url><loc>a</loc></url></urlset>", "a"},
		{"<html><head><![if !IE]><link rel=\"stylesheet\" href=\"a.css\"><![endif]><title>x</title></head><body><p>t</p><?php echo 1; ?><p>u</p></body></html>", "t\n\nu"},
	},
	// Converts_Headings
	"Converts_Headings": {
		{"<h1>Title</h1><h2>Sub</h2><h6>Six</h6>text", "# Title\n\n## Sub\n\n###### Six\n\ntext"},
		{"<h1>a<br>b</h1>", "# a b"},
		{"<h2> spaced \n  out </h2>", "## spaced out"},
		{"<h2><b>x</b></h2>", "## **x**"},
		{"<h2>Heading with <a href=\"/a\">link</a> and <code>code</code></h2><h3></h3><h4>C #</h4>", "## Heading with [link](/a) and `code`\n\n#### C \\#"},
		{"<h3>1. Numbered # and - plain</h3>", "### 1. Numbered # and - plain"},
		{"<ul><li><h3>in li</h3></li></ul>", "- ### in li"},
		{"<a href=\"/h\"><h2>linked</h2></a>", "## [linked](/h)"},
		{"<h2><img src=\"i.png\" alt=\"img\"></h2>", "## ![img](i.png)"},
		{"<h2><div>block</div><p>inside</p></h2>after", "## block inside\n\nafter"},
		{"<h7>seven</h7>", "seven"},
	},
	// Converts_Emphasis
	"Converts_Emphasis": {
		{"Hello <b>bold</b>, <strong>strong</strong>, <i>italic</i>, <em>em</em>", "Hello **bold**, **strong**, *italic*, *em*"},
		{"<b>bold <i>both</i></b> <i>a</i><b>b</b> <b>a</b> <b>b</b> <b><b>x</b></b>", "**bold *both*** *a***b** **a** **b** **x**"},
		{"<p><b> bold </b>text<b>a</b><b>b</b> <i></i><b><i>both</i></b></p>", "**bold** text**ab** ***both***"},
		{"foo<b> bar </b>baz <b>  </b>x<b><br></b>y", "foo **bar** baz x  \ny"},
		{"<em>a<p>b</p>c</em>", "*a*\n\n*b*\n\n*c*"},
		{"in<b>tra</b>word", "in**tra**word"},
		{"<q>q</q> <s>s</s> <strike>strike</strike> <del>del</del> <ins>ins</ins> <u>u</u> <mark>mark</mark> <small>small</small> <var>v</var> <cite>c</cite> <abbr title=\"t\">abbr</abbr>", "\"q\" ~~s~~ ~~strike~~ ~~del~~ ins u mark small *v* *c* abbr"},
		{"H<sub>2</sub>O x<sup>2</sup>", "H<sub>2</sub>O x<sup>2</sup>"},
	},
	// Converts_EmphasisNextToPunctuation
	"Converts_EmphasisNextToPunctuation": {
		{"<b>Note:</b> text and <b>Note:</b>text", "**Note:** text and **Note:**<!---->text"},
		{"foo<b>:</b>bar <b>a</b>b", "foo<!---->**:**<!---->bar **a**b"},
		{"text<b>(bold)</b> and x<b><a href=\"/u\">link</a></b>y", "text<!---->**(bold)** and x<!---->**[link](/u)**<!---->y"},
		{"这是<b>「重点」</b>内容", "这是<!---->**「重点」**<!---->内容"},
		{"<b>foo:</b><i>bar</i> <b><i>x!</i></b>y a<del>(b)</del>c", "**foo:**<!---->*bar* ***x!***<!---->y a<!---->~~(b)~~<!---->c"},
		{"<p>start <b>\"quoted\"</b> end. <b>!</b> <i>(x)</i>.</p><p><b>(at start)</b>z</p>", "start **\"quoted\"** end. **!** *(x)*.\n\n**(at start)**<!---->z"},
		{"x<b><code>c</code></b>y", "x<!---->**`c`**<!---->y"},
	},
	// Converts_Links
	"Converts_Links": {
		{"<a href=\"https://example.com/a?b=1&amp;c=2\" title=\"The title\">link</a>.", "[link](https://example.com/a?b=1&c=2 \"The title\")."},
		{"<a>no href</a> <a href=\"\">empty</a> <a href=\"#\">hash</a> <a href=\"#frag\">frag</a> <a href=\"javascript:void(0)\">js</a> <a href=\"mailto:a@b.c\">mail</a>", "no href empty hash [frag](#frag) js [mail](mailto:a@b.c)"},
		{"<a href=\"/a b/c(d)\">spaces</a> <a href=\"/x)\">paren</a>", "[spaces](/a%20b/c(d)) [paren](/x%29)"},
		{"<a href=\"x\"><img src=\"i.png\" alt=\"a\"></a> <a href=\"outer\">out <a href=\"inner\">in</a></a> <a href=\"x\"></a>", "[![a](i.png)](x) [out in](outer)"},
		{"<a href=\"/t\" title='say \"hi\" \\ there'>t</a>", "[t](/t \"say \\\"hi\\\" \\\\ there\")"},
		{"Hello!<a href=\"/x\">link</a>", "Hello\\![link](/x)"},
		{"<a href=\"/u\">a ] b [ c</a>", "[a \\] b \\[ c](/u)"},
		{"<a href=\"/u\"> spaced </a>text", "[spaced](/u) text"},
		{"<a href=\"/card\"><div><h3>Card title</h3><p>Card text</p></div></a>", "### [Card title](/card)\n\n[Card text](/card)"},
	},
	// Converts_Images
	"Converts_Images": {
		{"<img src=\"/i.png\" alt=\"An [alt] text\" title=\"T\">", "![An \\[alt\\] text](/i.png \"T\")"},
		{"<img src=\"a.png\" alt=\"line\nbreak\"> x <a href=\"/l\"><img src=\"b.png\"></a>", "![line break](a.png) x [![](b.png)](/l)"},
		{"<img data-src=\"lazy.jpg\" src=\"data:image/gif;base64,AAAA\"> <img src=\"data:image/gif;base64,AAAA\"><img alt=\"no src\">", "![](lazy.jpg)"},
		{"<img src=\"spacer.gif\" data-lazy-src=\"real.jpg\" alt=\"x\"> <img data-original=\"o.jpg\">", "![x](real.jpg) ![](o.jpg)"},
		{"<picture><source srcset=\"a.webp\"><img src=\"a.jpg\" alt=\"pic\"></picture>", "![pic](a.jpg)"},
		{"<figure><img src=\"f.png\" alt=\"fig\"><figcaption>Caption</figcaption></figure>", "![fig](f.png)\n\nCaption"},
	},
	// Converts_Lists
	"Converts_Lists": {
		{"<ul><li>one</li><li>two<ul><li>nested a</li><li>nested b</li></ul></li><li><p>para one</p><p>para two</p></li></ul><ol start=\"3\"><li>three</li><li>four</li></ol>", "- one\n- two\n  - nested a\n  - nested b\n- para one\n\n  para two\n\n3. three\n4. four"},
		{"<ul><li></li><li>a</li><li><ul><li>only nested</li></ul></li><li><p>p1</p></li><li><p>p2</p></li></ul>", "- a\n- - only nested\n- p1\n- p2"},
		{"<ol><li>1</li><li>2</li><li>3</li><li>4</li><li>5</li><li>6</li><li>7</li><li>8</li><li>9</li><li>ten<ul><li>nested</li></ul></li></ol>", "1. 1\n2. 2\n3. 3\n4. 4\n5. 5\n6. 6\n7. 7\n8. 8\n9. 9\n10. ten\n    - nested"},
		{"<ol start=\"0\"><li>zero</li></ol>", "0. zero"},
		{"<ul><li>item<ul><li>nested</li></ul>text after</li><li>next</li></ul><p>after list</p>", "- item\n  - nested\n\n  text after\n- next\n\nafter list"},
		{"<ol><li><p>Loose one</p><p>More</p></li><li>Two<ol><li>Sub<ul><li>Leaf</li></ul></li></ol></li></ol>", "1. Loose one\n\n   More\n2. Two\n   1. Sub\n      - Leaf"},
		{"<ul><li>a</li></ul><ul><li>b</li></ul><ul><li>c</li></ul>", "- a\n\n* b\n\n- c"},
		{"<ol><li>a</li></ol><ol><li>b</li></ol>", "1. a\n\n1) b"},
		{"<ul><li>a</li></ul><ol><li>b</li></ol><ul><li>c</li></ul><p>x</p><ul><li>d</li></ul>", "- a\n\n1. b\n\n- c\n\nx\n\n- d"},
		{"<ul><li>a<ul><li>n1</li></ul></li><li><ul><li>n2</li></ul></li></ul>", "- a\n  - n1\n- - n2"},
		{"<ul><li><input type=\"checkbox\" checked> done</li><li><input type=checkbox>todo</li><li>plain <input type=\"checkbox\"></li></ul>", "- [x] done\n- [ ] todo\n- plain"},
		{"<li>outside</li><menu><li>menu</li></menu>", "- outside\n\n- menu"},
		{"<ul><li>1. x</li><li># x</li><li>- x</li></ul>", "- 1\\. x\n- \\# x\n- \\- x"},
		{"<ul><li>[ ] not a task</li><li>x [x] y</li></ul><p>[ ] plain</p>", "- \\[ ] not a task\n- x \\[x] y\n\n[ ] plain"},
		{"<dl><dt>Term</dt><dd>Definition</dd><dt>Other</dt><dd>One</dd><dd>Two</dd></dl>", "Term\n: Definition\n\nOther\n: One\n: Two"},
		{"<ul><li><dl><dt>T</dt><dd>D</dd></dl></li></ul><dl><dt>alone</dt></dl>", "- T\n  : D\n\nalone"},
	},
	// Converts_Quotes
	"Converts_Quotes": {
		{"<blockquote><p>Quote one</p><p>Quote two</p><ul><li>item</li></ul></blockquote>after", "> Quote one\n>\n> Quote two\n>\n> - item\n\nafter"},
		{"<blockquote>one<blockquote>two<blockquote>three</blockquote></blockquote><h2>H</h2></blockquote>", "> one\n>\n> > two\n> >\n> > > three\n>\n> ## H"},
		{"<ul><li>a<blockquote><ul><li>deep</li></ul><p>para</p></blockquote></li></ul>", "- a\n\n  > - deep\n  >\n  > para"},
		{"<blockquote>&gt; x<br>y</blockquote>", "> \\> x  \n> y"},
	},
	// Converts_Code
	"Converts_Code": {
		{"Text <code>a `b` c</code> and <kbd>Ctrl</kbd> <samp>out</samp> <tt>tt</tt>", "Text ``a `b` c`` and `Ctrl` `out` `tt`"},
		{"x<code></code>y <code> </code> <code>a\nb</code> <a href=\"/u\"><code>in link</code></a>", "xy `a b` [`in link`](/u)"},
		{"<code>`tick`</code>", "`` `tick` ``"},
		{"<code>&lt;b&gt; *not* _md_ &amp;amp; <i>tags</i> gone</code>", "`<b> *not* _md_ &amp; tags gone`"},
		{"<pre><code class=\"language-csharp\">var x = 1;\nif (x &lt; 2) { }\n</code></pre>", "```csharp\nvar x = 1;\nif (x < 2) { }\n```"},
		{"<pre>\nfirst\n  second\n\nfourth</pre>", "```\nfirst\n  second\n\nfourth\n```"},
		{"<pre>a<br>b ``` c</pre>", "````\na\nb ``` c\n````"},
		{"<pre class=\"lang-js\">let x;</pre><pre class=\"brush language-&quot;x\">y</pre>", "```js\nlet x;\n```\n\n```\ny\n```"},
		{"<pre><code class=\"hljs language-python\"><span class=\"kw\">def</span> f(): <span>pass</span></code></pre>", "```python\ndef f(): pass\n```"},
		{"<blockquote><pre>line1\n\nline3</pre></blockquote><ul><li><pre>in li</pre></li></ul>", "> ```\n> line1\n>\n> line3\n> ```\n\n- ```\n  in li\n  ```"},
		{"<pre>one\r\ntwo\rthree</pre>", "```\none\ntwo\nthree\n```"},
		{"<pre></pre><pre>  \n </pre>x<xmp><b>raw</b></xmp>", "x\n\n```\n<b>raw</b>\n```"},
	},
	// Converts_Tables
	"Converts_Tables": {
		{"<table><thead><tr><th>Name</th><th>Price</th></tr></thead><tbody><tr><td>Tea</td><td>1 | 2</td></tr><tr><td colspan=\"2\">wide</td></tr></tbody></table>", "| Name | Price |\n| --- | --- |\n| Tea | 1 \\| 2 |\n| wide |  |"},
		{"<table><tr><th>A</th><th>B</th></tr><tr><td>1</td><td>2</td></tr></table>", "| A | B |\n| --- | --- |\n| 1 | 2 |"},
		{"<table><tr><td>a</td><td>b</td></tr><tr><td>c</td><td>d</td></tr></table>", "|  |  |\n| --- | --- |\n| a | b |\n| c | d |"},
		{"<table><tr><th>UPC</th><td>a897</td></tr><tr><th>Type</th><td>Books</td></tr></table>", "|  |  |\n| --- | --- |\n| UPC | a897 |\n| Type | Books |"},
		{"<table><caption>The <b>caption</b></caption><thead><tr><td>h1</td><td>h2</td><td>h3</td></tr></thead><tr><td><b>bold</b> <a href=\"/l\">link</a></td><td><code>a|b</code><br>line2</td><td><ul><li>x</li><li>y</li></ul></td></tr><tr><td></td><td><p>p1</p><p>p2</p></td></tr><tfoot><tr><td>f</td></tr></tfoot></table>", "The **caption**\n\n| h1 | h2 | h3 |\n| --- | --- | --- |\n| **bold** [link](/l) | `a\\|b`<br>line2 | - x<br>- y |\n|  | p1<br>p2 |  |\n| f |  |  |"},
		{"<table><tr><td rowspan=\"2\">A</td><td>B</td></tr><tr><td>C</td></tr><tr><td>D</td><td>E</td></tr></table>", "|  |  |\n| --- | --- |\n| A | B |\n|  | C |\n| D | E |"},
		{"<table><tr><th rowspan=\"2\">Name</th><th colspan=\"2\">Size</th></tr><tr><th>W</th><th>H</th></tr><tr><td>Box</td><td>1</td><td>2</td></tr></table>", "| Name | Size |  |\n| --- | --- | --- |\n|  | W | H |\n| Box | 1 | 2 |"},
		{"<table><td>x</td><td>y</td><tr><td>1</td><td>2</td><td>3</td></tr></table>", "|  |  |  |\n| --- | --- | --- |\n| x | y |  |\n| 1 | 2 | 3 |"},
		{"<table><tr><td>A<td>B<tr><td>C<td>D</table>after", "|  |  |\n| --- | --- |\n| A | B |\n| C | D |\n\nafter"},
		{"<b><table><tr><th>a</th><th>b</th></tr><tr><td>1</td><td>2</td></tr></table></b>text", "| **a** | **b** |\n| --- | --- |\n| **1** | **2** |\n\ntext"},
		{"<ol><li>one<pre>code\n  indented</pre></li><li>two<blockquote>quote</blockquote></li><li><table><tr><th>h1</th><th>h2</th></tr><tr><td>1</td><td>2</td></tr></table></li></ol>", "1. one\n\n   ```\n   code\n     indented\n   ```\n2. two\n\n   > quote\n3. | h1 | h2 |\n   | --- | --- |\n   | 1 | 2 |"},
		{"<table><tr><th>a</th><th>b</th></tr><tr><td><h3>H</h3><blockquote>q</blockquote><pre>c d</pre><hr>x</td><td>text <div>div</div> more</td></tr></table>", "| a | b |\n| --- | --- |\n| H<br>q<br>`c d`<br>x | text<br>div<br>more |"},
	},
	// Converts_LayoutTables
	"Converts_LayoutTables": {
		{"<table><tr><td>only</td></tr><tr><td>column</td></tr></table>", "only\n\ncolumn"},
		{"<table><tr><td><p>left block</p></td><td><div>right block</div></td></tr></table>", "left block\n\nright block"},
		{"<table role=\"presentation\"><tr><td>a</td><td>b</td></tr><tr><td>c</td><td>d</td></tr></table>", "a\n\nb\n\nc\n\nd"},
		{"<table><tr><td><table><tr><td>inner 1</td><td>inner 2</td></tr><tr><td>x</td><td>y</td></tr></table></td><td><h2>Side</h2><p>layout</p></td></tr></table>", "|  |  |\n| --- | --- |\n| inner 1 | inner 2 |\n| x | y |\n\n## Side\n\nlayout"},
		{"<td>cell outside</td><tr><td>row outside</td></tr>", "cell outside\n\nrow outside"},
		{"<table></table><table><tr></tr></table>x", "x"},
	},
	// Converts_Escapes
	"Converts_Escapes": {
		{"<p>snake_case and _private and 2 * 3 and *star* and [1] and [x](y) and a < b and AT&amp;T &amp;copy; `code` ~approx ~~strike~~</p>", "snake_case and \\_private and 2 * 3 and \\*star\\* and [1] and [x\\](y) and a < b and AT&T \\&copy; \\`code\\` ~approx \\~\\~strike\\~\\~"},
		{"<p>C:\\path\\to and a\\*b and foo_ and _foo_bar_ and __init__ and * and **bold** and a*b*c</p>", "C:\\path\\to and a\\\\\\*b and foo\\_ and \\_foo_bar\\_ and \\_\\_init\\_\\_ and * and \\*\\*bold\\*\\* and a\\*b\\*c"},
		{"<p>[link]: http://x</p>", "[link\\]: http://x"},
		{"<p>![img](x) and &lt;div&gt; and &amp;amp; and 1) one</p>", "![img\\](x) and \\<div> and \\&amp; and 1) one"},
		{"<p>&lt;b&gt; &#42;star&#42; a&nbsp;b &#95;x&#95; &lt;3 &lt;/p&gt;</p>", "\\<b> \\*star\\* a b \\_x\\_ <3 \\</p>"},
		{"<p>http://example.com/a_b_c?x=1&y=2</p>", "http://example.com/a_b_c?x=1&y=2"},
		{"<p># not heading</p><p>- not list</p><p>1. not ordered</p><p>> not quote</p><p>+ plus</p><p>---</p><p>2024. Year</p>", "\\# not heading\n\n\\- not list\n\n1\\. not ordered\n\n\\> not quote\n\n\\+ plus\n\n\\---\n\n2024\\. Year"},
		{"<p>-5</p><p>- 5</p><p>+1</p><p>#hashtag</p><p>####### seven</p><p>12) x</p><p>1234567890. ten digits</p>", "-5\n\n\\- 5\n\n+1\n\n#hashtag\n\n####### seven\n\n12\\) x\n\n1234567890. ten digits"},
		{"<p>===</p><p>a | b</p><p>---|---</p><p>~~~</p><p>a ~ b</p>", "\\===\n\na | b\n\n\\---|---\n\n\\~\\~\\~\n\na ~ b"},
		{"a<br>- b<br>===<br>1. c<br>| - | - |", "a  \n\\- b  \n\\===  \n1\\. c  \n\\| - | - |"},
	},
	// Converts_OnlyWhatABrowserShows
	"Converts_OnlyWhatABrowserShows": {
		{"<html><head><title>T</title><meta charset=\"utf-8\"><style>p{}</style></head><body><select><option>opt</option></select><textarea>ta</textarea><svg><text>svg</text></svg><button>Button</button> <label>Label</label><template><p>t</p></template><noscript>ns</noscript><iframe>if</iframe>end</body></html>", "Button Labelend"},
		{"<div>One</div><script>var a = \"<p>no</p>\";</script><style>p > b {}</style><!-- <b>c</b> -->Two", "One\n\nTwo"},
		{"text <!-- c --> more</span> stray <span>unclosed", "text more stray unclosed"},
		{"<!DOCTYPE html><p>after doctype</p>", "after doctype"},
		{"<script>var first = 1;</script><style>p{}</style><title>T</title>the first tag of a page is not asked for", "the first tag of a page is not asked for"},
	},
}

func TestMarkdownCases(t *testing.T) {
	for name, cases := range markdownCases {
		for _, c := range cases {
			if got := HTMLToMarkdown(c[0]); got != c[1] {
				t.Errorf("%s: %q\n  got:  %q\n  want: %q", name, c[0], got, c[1])
			}
			if name == "Declarations_DoNotHideThePage" {
				if got := Parse(c[0]).Markdown(); got != c[1] {
					t.Errorf("%s (document): %q\n  got:  %q\n  want: %q", name, c[0], got, c[1])
				}
			}
		}
	}
}
