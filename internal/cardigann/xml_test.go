package cardigann

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

const fixtureTorznabXML = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:torznab="http://torznab.com/schemas/2015/feed">
<channel>
<title>Test Tracker</title>
<item>
  <title><![CDATA[Some.Movie.2024.1080p]]></title>
  <guid>https://example.com/details/123</guid>
  <link>https://example.com/details/123</link>
  <pubDate>Sat, 18 Jul 2026 07:33:19 +0800</pubDate>
  <enclosure url="https://example.com/download/123.torrent" length="1500000000" type="application/x-bittorrent" />
  <torznab:attr name="size" value="1500000000" />
  <torznab:attr name="seeders" value="42" />
  <torznab:attr name="leechers" value="7" />
</item>
<item>
  <title>Another.Show.S01E01</title>
  <guid>https://example.com/details/456</guid>
  <link>https://example.com/details/456</link>
  <pubDate>Sun, 19 Jul 2026 08:00:00 +0000</pubDate>
  <enclosure url="https://example.com/download/456.torrent" length="350000000" type="application/x-bittorrent" />
  <torznab:attr name="size" value="350000000" />
  <torznab:attr name="seeders" value="10" />
  <torznab:attr name="leechers" value="2" />
</item>
</channel>
</rss>`

func testXMLDefinition() *Definition {
	return &Definition{
		ID:    "testxml",
		Links: []string{"https://example.com/"},
		Search: SearchBlock{
			Paths: []SearchPath{{Path: "rss", Response: &ResponseBlock{Type: "xml"}}},
			Rows:  RowsBlock{Selector: "rss > channel > item"},
			Fields: map[string]Field{
				"title":   {Selector: "title"},
				"details": {Selector: "guid"},
				"download": {
					Selector:  "enclosure",
					Attribute: "url",
				},
				"size": {
					Selector:  "[name=size]",
					Attribute: "value",
				},
				"seeders": {
					Selector:  "[name=seeders]",
					Attribute: "value",
				},
				"leechers": {
					Selector:  "[name=leechers]",
					Attribute: "value",
				},
				"date": {Selector: "pubDate"},
			},
		},
	}
}

// ParseXMLResults' row/field pipeline (#430): a row selector that mixes
// plain descendant/child combinators ("rss > channel > item") with
// torznab:attr elements matched purely by their own name="..." attribute
// selector, the convention every XML/Torznab definition in the catalog
// uses -- never a namespace-prefixed tag name.
func TestParseXMLResultsTorznabAttrs(t *testing.T) {
	def := testXMLDefinition()
	results, err := ParseXMLResults(def, []byte(fixtureTorznabXML), nil)
	if err != nil {
		t.Fatalf("ParseXMLResults: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d: %+v", len(results), results)
	}

	first := results[0]
	if first.Title != "Some.Movie.2024.1080p" {
		t.Errorf("title = %q, want CDATA content with no markers", first.Title)
	}
	if first.Details != "https://example.com/details/123" {
		t.Errorf("details = %q", first.Details)
	}
	if first.Download != "https://example.com/download/123.torrent" {
		t.Errorf("download = %q", first.Download)
	}
	if first.Size != "1500000000" {
		t.Errorf("size = %q", first.Size)
	}
	if first.Seeders != 42 {
		t.Errorf("seeders = %d", first.Seeders)
	}
	if first.Leechers != 7 {
		t.Errorf("leechers = %d", first.Leechers)
	}

	second := results[1]
	if second.Title != "Another.Show.S01E01" {
		t.Errorf("second title = %q", second.Title)
	}
	if second.Seeders != 10 || second.Leechers != 2 {
		t.Errorf("second seeders/leechers = %d/%d", second.Seeders, second.Leechers)
	}
}

// A non-self-closing <link>...</link> is ordinary RSS, but HTML5 always
// treats <link> as a void element -- the main reason ParseXMLResults can't
// just reuse goquery.NewDocumentFromReader against XML content. Prove
// newXMLDocument keeps its text content instead of silently dropping it.
func TestParseXMLResultsNonSelfClosingLinkKeepsText(t *testing.T) {
	const body = `<rss><channel><item>
  <link>https://example.com/details/789</link>
</item></channel></rss>`
	def := &Definition{
		ID: "testxml",
		Search: SearchBlock{
			Rows:   RowsBlock{Selector: "item"},
			Fields: map[string]Field{"details": {Selector: "link"}},
		},
	}
	results, err := ParseXMLResults(def, []byte(body), nil)
	if err != nil {
		t.Fatalf("ParseXMLResults: %v", err)
	}
	if len(results) != 1 || results[0].Details != "https://example.com/details/789" {
		t.Fatalf("expected link text preserved, got %+v", results)
	}
}

// An unclosed-in-HTML5 custom element like <torznab:attr .../> must not
// swallow a later sibling as its own child -- each attr stays a sibling of
// the next, and of whatever ordinary element (e.g. a second <item>)
// follows it.
func TestParseXMLResultsSelfClosingCustomElementsDontNest(t *testing.T) {
	const body = `<rss xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>
<item>
  <title>First</title>
  <torznab:attr name="seeders" value="1" />
  <torznab:attr name="leechers" value="2" />
</item>
<item>
  <title>Second</title>
  <torznab:attr name="seeders" value="3" />
  <torznab:attr name="leechers" value="4" />
</item>
</channel></rss>`
	def := &Definition{
		ID: "testxml",
		Search: SearchBlock{
			Rows: RowsBlock{Selector: "item"},
			Fields: map[string]Field{
				"title":    {Selector: "title"},
				"seeders":  {Selector: "[name=seeders]", Attribute: "value"},
				"leechers": {Selector: "[name=leechers]", Attribute: "value"},
			},
		},
	}
	results, err := ParseXMLResults(def, []byte(body), nil)
	if err != nil {
		t.Fatalf("ParseXMLResults: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results (items must stay siblings), got %d: %+v", len(results), results)
	}
	if results[0].Title != "First" || results[0].Seeders != 1 || results[0].Leechers != 2 {
		t.Errorf("first result = %+v", results[0])
	}
	if results[1].Title != "Second" || results[1].Seeders != 3 || results[1].Leechers != 4 {
		t.Errorf("second result = %+v", results[1])
	}
}

func TestParseXMLResultsMissingRequiredFieldFails(t *testing.T) {
	const body = `<rss><channel><item><title>X</title></item></channel></rss>`
	def := &Definition{
		ID: "testxml",
		Search: SearchBlock{
			Rows:   RowsBlock{Selector: "item"},
			Fields: map[string]Field{"details": {Selector: "guid"}},
		},
	}
	if _, err := ParseXMLResults(def, []byte(body), nil); err == nil {
		t.Fatal("expected error for missing required field (details has no match), got nil")
	}
}

// Search itself (not just ParseXMLResults directly) dispatches to the xml
// response type when a search path declares it, fetching over plain HTTP
// the same way the html/json types already do.
func TestSearchDispatchesXMLResponseType(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(fixtureTorznabXML))
	}))
	defer server.Close()

	def := testXMLDefinition()
	def.Links = []string{server.URL}
	results, err := Search(context.Background(), def, Query{Keywords: "test"}, nil, server.Client())
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d: %+v", len(results), results)
	}
	if results[0].Download != "https://example.com/download/123.torrent" {
		t.Errorf("download = %q", results[0].Download)
	}
}
