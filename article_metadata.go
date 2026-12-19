package fasthtmlparser

import (
	"strings"
)

// articleMetadata is what the page says about its article: JSON-LD first, then the meta tags. "" is none.
type articleMetadata struct {
	title, byline, excerpt, siteName, publishedTime, image string
}

func (e *articleExtractor) readMetadata() articleMetadata {
	jsonLD := e.readJSONLD()
	values := make(map[string]string)
	src := e.src

	for i := range e.count {
		n := &e.nodes[i]
		if n.key != int16(TagMeta) {
			continue
		}
		var name, property, content string
		hasName, hasProperty, hasContent := false, false, false
		scanner := attributeScanner(n)
		for {
			nameStart, nameLen, valueStart, valueLen, ok := scanner.next()
			if !ok {
				break
			}
			if valueStart < 0 {
				continue
			}
			attribute := src[nameStart : nameStart+nameLen]
			value := src[valueStart : valueStart+valueLen]
			switch {
			case mdEqualFold(attribute, "name"):
				if !hasName {
					name, hasName = decodeHTML(value, true), true
				}
			case mdEqualFold(attribute, "property"):
				if !hasProperty {
					property, hasProperty = decodeHTML(value, true), true
				}
			case mdEqualFold(attribute, "content"):
				if !hasContent {
					content, hasContent = decodeHTML(value, true), true
				}
			}
		}
		content = netTrim(content)
		if content == "" {
			continue
		}

		matched := false
		if hasProperty {
			for _, match := range metaPropertyMatches(property) {
				values[netToLower(removeNetSpaces(match))] = content // the last one counts, as in Readability
				matched = true
			}
		}
		if !matched && hasName && metaNamePattern.MatchString(name) {
			values[strings.ReplaceAll(netToLower(removeNetSpaces(name)), ".", ":")] = content
		}
	}

	get := func(keys ...string) (string, bool) {
		for _, key := range keys {
			if value, ok := values[key]; ok && netTrim(value) != "" {
				return value, true
			}
		}
		return "", false
	}
	or := func(value string, has bool, keys ...string) (string, bool) {
		if has {
			return value, true
		}
		return get(keys...)
	}

	var m articleMetadata
	title, _ := or(jsonLD.title, jsonLD.title != "", "dc:title", "dcterm:title", "og:title", "weibo:article:title", "weibo:webpage:title", "title", "twitter:title", "parsely-title")
	byline, hasByline := or(jsonLD.byline, jsonLD.hasByline, "dc:creator", "dcterm:creator", "author", "parsely-author")
	excerpt, _ := or(jsonLD.excerpt, jsonLD.excerpt != "", "dc:description", "dcterm:description", "og:description", "weibo:article:description", "weibo:webpage:description", "description", "twitter:description")
	siteName, _ := or(jsonLD.siteName, jsonLD.siteName != "", "og:site_name")
	published, _ := or(jsonLD.publishedTime, jsonLD.publishedTime != "", "article:published_time", "parsely-pub-date", "dc:date", "dcterm:date")
	image, hasImage := or(jsonLD.image, jsonLD.hasImage, "og:image", "twitter:image", "twitter:image:src", "og:image:url", "og:image:secure_url")

	// article:author is often the address of the author's page, which is no name
	if !hasByline {
		if author, ok := get("article:author"); ok && !strings.Contains(author, "://") {
			byline = author
		}
	}

	m.title = tidyMetadata(title)
	m.byline = tidyMetadata(byline)
	m.excerpt = tidyMetadata(excerpt)
	m.siteName = tidyMetadata(siteName)
	m.publishedTime = tidyMetadata(published)
	if hasImage {
		m.image = webAddress(e.resolve(netTrim(image)))
	}
	return m
}

// tidyMetadata: the values may hold entities written twice ("&amp;amp;") and line breaks.
func tidyMetadata(value string) string {
	if value == "" {
		return ""
	}
	return netTrim(netSpacesPattern.ReplaceAllLiteralString(decodeHTML(value, false), " "))
}

// webAddress returns the address when it is an http or https one (made absolute, or relative on a page without an
// address); "" otherwise. As in .NET: an address with a scheme is kept when System.Uri reads it as http or https;
// one without is kept unless a ':' comes before any '/', '?' or '#'.
func webAddress(u string) string {
	if u == "" {
		return ""
	}
	if colon := schemeEnd(u); colon > 0 {
		scheme := u[:colon]
		if !mdEqualFold(scheme, "http") && !mdEqualFold(scheme, "https") {
			return ""
		}
		rest := u[colon+1:]
		if len(rest) >= 2 && rest[0] == '/' && rest[1] == '/' && validAuthority(rest[2:]) {
			return u
		}
		return ""
	}
	colon := strings.IndexByte(u, ':')
	stop := strings.IndexAny(u, "/?#")
	if colon >= 0 && (stop < 0 || colon < stop) {
		return ""
	}
	return u
}

// resolve makes an address from the metadata absolute against the page, when the page has an address.
func (e *articleExtractor) resolve(u string) string {
	if e.doc.base == nil {
		return u
	}
	return resolveAsDotNet(u, e.doc.base)
}

// ----- JSON-LD -----

type articleJSONLD struct {
	title, byline, excerpt, siteName, publishedTime, image string
	hasByline, hasImage                                    bool // set, maybe to "" ("author": "")
}

// readJSONLD returns the metadata of the first item of an article type in the JSON-LD of the page. The blocks are
// read by JSONLD (arrays and "@graph" opened, broken blocks put right where it can be done); the fields are taken
// as Readability takes them. {"@id"} references are not followed on purpose: on real pages the publisher they lead
// to is the company rather than the site, and the "primaryimage" may be any picture of the text, while
// og:site_name and og:image, which come next, are what the site meant.
func (e *articleExtractor) readJSONLD() articleJSONLD {
	for _, item := range e.doc.JSONLD().Items {
		for _, t := range item.Types {
			if isArticleType(t) {
				return e.readArticle(item.Value)
			}
		}
	}
	return articleJSONLD{}
}

var articleTypes = map[string]bool{
	"Article": true, "AdvertiserContentArticle": true, "NewsArticle": true, "AnalysisNewsArticle": true,
	"AskPublicNewsArticle": true, "BackgroundNewsArticle": true, "OpinionNewsArticle": true,
	"ReportageNewsArticle": true, "ReviewNewsArticle": true, "Report": true, "SatiricalArticle": true,
	"ScholarlyArticle": true, "MedicalScholarlyArticle": true, "SocialMediaPosting": true, "BlogPosting": true,
	"LiveBlogPosting": true, "DiscussionForumPosting": true, "TechArticle": true, "APIReference": true,
	"Recipe": true, "HowTo": true,
}

func isArticleType(t string) bool {
	if t == "" {
		return false
	}
	if slash := strings.LastIndexByte(t, '/'); slash >= 0 {
		t = t[slash+1:] // "http://example.org/vocab/NewsArticle"
	}
	return articleTypes[t]
}

func (e *articleExtractor) readArticle(article *JSONValue) articleJSONLD {
	var m articleJSONLD

	// strings as written: entities are decoded once, by tidyMetadata, as for the meta tags
	name := jsonLDString(article, "name")
	headline := jsonLDString(article, "headline")
	if name != "" && headline != "" && name != headline {
		// both: the name, unless only the headline is like the title of the page
		pageTitle := e.articleTitle()
		if pageTitle != "" && textSimilarity(headline, pageTitle) > 0.75 && textSimilarity(name, pageTitle) <= 0.75 {
			m.title = headline
		} else {
			m.title = name
		}
	} else if headline != "" {
		m.title = headline
	} else {
		m.title = name
	}

	if author := article.Get("author"); author != nil {
		m.byline, m.hasByline = jsonLDNames(author)
	}
	m.excerpt = jsonLDString(article, "description")
	if publisher := article.Get("publisher"); publisher != nil && publisher.Kind == JSONObject {
		m.siteName = jsonLDString(publisher, "name")
	}
	m.publishedTime = jsonLDString(article, "datePublished")
	if image := article.Get("image"); image != nil {
		m.image, m.hasImage = jsonLDImageURL(image)
	}
	return m
}

// jsonLDString: a string property that is not white space, trimmed; "" otherwise.
func jsonLDString(v *JSONValue, property string) string {
	if value := v.Get(property); value != nil && value.Kind == JSONString {
		return netTrim(value.Text)
	}
	return ""
}

// jsonLDNames: "name" of an object, the names of an array of them joined with ", ", or a plain string as it is.
func jsonLDNames(author *JSONValue) (string, bool) {
	switch author.Kind {
	case JSONString:
		return author.Text, true
	case JSONObject:
		name := jsonLDString(author, "name")
		return name, name != ""
	case JSONArray:
		var names []string
		for i := range author.Items {
			if one, ok := jsonLDNames(&author.Items[i]); ok && one != "" {
				names = append(names, netTrim(one))
			}
		}
		if len(names) == 0 {
			return "", false
		}
		return strings.Join(names, ", "), true
	}
	return "", false
}

func jsonLDImageURL(image *JSONValue) (string, bool) {
	switch image.Kind {
	case JSONString:
		return image.Text, true
	case JSONObject:
		if u := jsonLDString(image, "url"); u != "" {
			return u, true
		}
		u := jsonLDString(image, "contentUrl")
		return u, u != ""
	case JSONArray:
		for i := range image.Items {
			if u, ok := jsonLDImageURL(&image.Items[i]); ok && u != "" {
				return u, true
			}
		}
	}
	return "", false
}

// ----- the title -----

// pageTitle is the text of the first <title>, trimmed; "" when it has none.
func (e *articleExtractor) pageTitle() string {
	for i := range e.count {
		if e.nodes[i].key == int16(TagTitle) {
			return netTrim(e.nodes[i].Text())
		}
	}
	return ""
}

// articleTitle is Readability's _getArticleTitle: the <title> without the name of the site ("Title | Site",
// "Site: Title"), or the only <h1> when the title is too short or too long.
func (e *articleExtractor) articleTitle() string {
	original := e.pageTitle()
	if original == "" {
		return e.heading()
	}

	title := original
	hierarchical := false

	switch {
	case separatorPattern.MatchString(title):
		hierarchical = hierarchicalPattern.MatchString(title)
		// before the last separator; if that is too short, after the first one
		title = beforeLastSeparatorPattern.ReplaceAllString(original, "$1")
		if netWordCount(title) < 3 {
			title = afterFirstSeparatorPattern.ReplaceAllString(original, "$1")
		}
	case strings.Contains(title, ": "):
		heading := false
		for i := 0; i < e.count && !heading; i++ {
			if k := e.nodes[i].key; (k == int16(TagH1) || k == int16(TagH2)) && netTrim(e.nodes[i].Text()) == netTrim(title) {
				heading = true
			}
		}
		if !heading {
			title = original[strings.LastIndexByte(original, ':')+1:]
			if netWordCount(title) < 3 {
				title = original[strings.IndexByte(original, ':')+1:]
			} else if netWordCount(original[:strings.IndexByte(original, ':')]) > 5 {
				title = original
			}
		}
	default:
		if length := utf16Len(title); length > 150 || length < 15 {
			if h1 := e.heading(); h1 != "" {
				title = h1
			}
		}
	}

	title = netSpacesPattern.ReplaceAllLiteralString(netTrim(title), " ")
	words := netWordCount(title)
	if words <= 4 && (!hierarchical || words != netWordCount(separatorCharsPattern.ReplaceAllLiteralString(original, ""))-1) {
		title = original
	}
	return title
}

// heading is the text of the only <h1> of the page; "" when it has none or more than one.
func (e *articleExtractor) heading() string {
	found, has := "", false
	for i := range e.count {
		if e.nodes[i].key != int16(TagH1) {
			continue
		}
		if has {
			return ""
		}
		found, has = e.nodes[i].Text(), true
	}
	return netTrim(found)
}
