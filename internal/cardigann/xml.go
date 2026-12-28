package cardigann

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

// ParseXMLResults parses an already-fetched XML/RSS/Torznab response body
// into Results, reusing the exact same row/field CSS-selector and filters
// pipeline ParseResults (the HTML response type) already runs -- just
// against a document built by newXMLDocument instead of goquery's own HTML
// parser (#430). See newXMLDocument's doc comment for why HTML parsing
// can't simply be pointed at XML content instead of a real XML parser.
func ParseXMLResults(def *Definition, body []byte, config map[string]string) ([]Result, error) {
	doc, err := newXMLDocument(body)
	if err != nil {
		return nil, fmt.Errorf("cardigann: %s: parse XML response: %w", def.ID, err)
	}
	return resultsFromDocument(def, doc, config)
}

// newXMLDocument parses an XML document into a *goquery.Document so the
// row/field CSS-selector pipeline this engine already has for the HTML
// response type (cascadia, via goquery) can run against it unchanged.
//
// Jackett's own Cardigann engine does the same thing for `response: type:
// xml`: it feeds the response through a dedicated XML parser (AngleSharp's
// XmlParser), not its HTML one, then runs the identical row/field selector
// and filters pipeline either way -- row selectors like "rss > channel >
// item" and field selectors like "[name=seeders]" (matching a
// <torznab:attr name="seeders" value="..."/> element by its own attribute,
// never by a namespace-prefixed tag name -- confirmed against every XML
// definition #430 unlocks) are plain CSS, the same subset already used for
// HTML.
//
// A real HTML5 parser (goquery.NewDocumentFromReader) can't just be pointed
// at XML content instead, despite that selector overlap: HTML5's "link" is
// always a void element, so a non-self-closing <link>http://...</link> --
// ordinary RSS -- would silently discard its own text content instead of
// erroring; an unclosed custom element like <torznab:attr .../> (HTML5
// doesn't know it's self-closing, since only its own fixed void-element
// list is ever treated that way) would swallow unrelated siblings as
// children until the next recognized end tag; and <title> is one of
// HTML5's own RCDATA elements, so a CDATA-wrapped <title><![CDATA[...]]>
// would come through with the literal CDATA markers still in the text
// instead of stripped. encoding/xml has none of these HTML-specific
// quirks: a self-closing element is just that, and CDATA is decoded to
// plain character data like any other text.
//
// Element and attribute names are lowercased while building the tree, the
// same ASCII folding golang.org/x/net/html's own tokenizer already applies
// when parsing HTML (and what cascadia's selector parser assumes when it
// lowercases a selector's own tag/attribute names): a field selector
// written as "pubDate", or an attribute lookup written as "Name", still
// matches an element the HTML parser would also have folded to "pubdate"/
// "name". XML namespace prefixes are dropped entirely (only the local part
// of the element name is kept) -- no definition in the catalog ever
// selects on a namespaced tag name; a <torznab:attr> element is always
// matched via its own name="..." attribute instead, so which tag it is
// (its prefix included) never needs to be compared.
func newXMLDocument(body []byte) (*goquery.Document, error) {
	dec := xml.NewDecoder(bytes.NewReader(body))
	// Strict=false and a named-entity table tolerate a real-world feed's
	// minor malformed-XML quirks (an unescaped "&", an HTML named entity
	// like "&nbsp;" that bare XML doesn't define). AutoClose is
	// deliberately left unset: xml.HTMLAutoClose is HTML5's own
	// void-element list, and auto-closing any of those tags (<link> is
	// one) on sight is exactly the HTML5-parser bug newXMLDocument exists
	// to avoid -- it would immediately end a real, non-self-closing
	// <link>...</link> the moment the opening tag is seen, discarding its
	// text content, then fail outright on the real closing tag that
	// follows with nothing left open to match it.
	dec.Strict = false
	dec.Entity = xml.HTMLEntity

	root := &html.Node{Type: html.DocumentNode}
	cur := root
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("decode: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &html.Node{
				Type: html.ElementNode,
				Data: strings.ToLower(t.Name.Local),
			}
			for _, a := range t.Attr {
				n.Attr = append(n.Attr, html.Attribute{Key: strings.ToLower(a.Name.Local), Val: a.Value})
			}
			cur.AppendChild(n)
			cur = n
		case xml.EndElement:
			if cur.Parent != nil {
				cur = cur.Parent
			}
		case xml.CharData:
			if cur != root {
				cur.AppendChild(&html.Node{Type: html.TextNode, Data: string(t)})
			}
		}
	}
	return goquery.NewDocumentFromNode(root), nil
}

// resultsFromDocument walks def.Search.Rows.Selector's matches in doc and
// extracts each via the shared field pipeline -- ParseResults' own loop,
// pulled out so ParseXMLResults can reuse it unchanged against a
// differently-built *goquery.Document.
func resultsFromDocument(def *Definition, doc *goquery.Document, config map[string]string) ([]Result, error) {
	var results []Result
	var rowErr error
	doc.Find(def.Search.Rows.Selector).EachWithBreak(func(_ int, row *goquery.Selection) bool {
		values, err := extractRow(row, def.Search.Fields, config)
		if err != nil {
			rowErr = fmt.Errorf("cardigann: %s: row %d: %w", def.ID, len(results), err)
			return false
		}
		results = append(results, resultFromValues(values))
		return true
	})
	if rowErr != nil {
		return nil, rowErr
	}
	return results, nil
}
