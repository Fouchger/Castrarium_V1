// The Torznab/Newznab side Castrarium serves (one feed per configured
// indexer), mirroring Prowlarr's own /{id}/api endpoint that its RSS button
// and "Torznab Url" point at.
package indexers

import (
	"encoding/xml"
	"strconv"
	"strings"
	"time"
)

type feedAttr struct {
	XMLName xml.Name `xml:"torznab:attr"`
	Name    string   `xml:"name,attr"`
	Value   string   `xml:"value,attr"`
}

type feedEnclosure struct {
	URL    string `xml:"url,attr"`
	Length int64  `xml:"length,attr"`
	Type   string `xml:"type,attr"`
}

type feedItem struct {
	Title     string        `xml:"title"`
	GUID      string        `xml:"guid"`
	Comments  string        `xml:"comments,omitempty"`
	PubDate   string        `xml:"pubDate,omitempty"`
	Size      int64         `xml:"size"`
	Link      string        `xml:"link"`
	Enclosure feedEnclosure `xml:"enclosure"`
	Attrs     []feedAttr
}

type feed struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	Torznab string     `xml:"xmlns:torznab,attr"`
	Title   string     `xml:"channel>title"`
	Items   []feedItem `xml:"channel>item"`
}

// FeedXML renders releases as a Torznab RSS document.
func FeedXML(title string, releases []Release) ([]byte, error) {
	out := feed{Version: "2.0", Torznab: "http://torznab.com/schemas/2015/feed", Title: title}
	for _, r := range releases {
		link := r.DownloadURL
		if r.MagnetURL != "" {
			link = r.MagnetURL
		}
		item := feedItem{
			Title: r.Title, GUID: r.GUID, Comments: r.InfoURL, Size: r.Size, Link: link,
			Enclosure: feedEnclosure{URL: link, Length: r.Size, Type: "application/x-bittorrent"},
		}
		if item.GUID == "" {
			item.GUID = link
		}
		if !r.PublishDate.IsZero() {
			item.PubDate = r.PublishDate.Format(time.RFC1123Z)
		}
		add := func(name, value string) { item.Attrs = append(item.Attrs, feedAttr{Name: name, Value: value}) }
		for _, c := range r.Categories {
			add("category", strconv.Itoa(c))
		}
		add("size", strconv.FormatInt(r.Size, 10))
		if r.Seeders != nil {
			add("seeders", strconv.Itoa(*r.Seeders))
			if r.Leechers != nil {
				add("peers", strconv.Itoa(*r.Seeders+*r.Leechers))
			}
		}
		if r.MagnetURL != "" {
			add("magneturl", r.MagnetURL)
		}
		out.Items = append(out.Items, item)
	}
	body, err := xml.MarshalIndent(out, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), body...), nil
}

// CapsXML renders the t=caps document for an indexer's categories.
func CapsXML(title string, categories []Category) ([]byte, error) {
	type cat struct {
		ID   int    `xml:"id,attr"`
		Name string `xml:"name,attr"`
		Subs []cat  `xml:"subcat"`
	}
	type mode struct {
		Available string `xml:"available,attr"`
		Params    string `xml:"supportedParams,attr"`
	}
	type caps struct {
		XMLName xml.Name `xml:"caps"`
		Server  struct {
			Title string `xml:"title,attr"`
		} `xml:"server"`
		Limits struct {
			Default int `xml:"default,attr"`
			Max     int `xml:"max,attr"`
		} `xml:"limits"`
		Search     mode  `xml:"searching>search"`
		TV         mode  `xml:"searching>tv-search"`
		Movie      mode  `xml:"searching>movie-search"`
		Categories []cat `xml:"categories>category"`
	}
	var c caps
	c.Server.Title = strings.TrimSpace(title)
	c.Limits.Default, c.Limits.Max = 100, 100
	c.Search, c.TV, c.Movie = mode{"yes", "q"}, mode{"yes", "q"}, mode{"yes", "q"}
	for _, p := range categories {
		node := cat{ID: p.ID, Name: p.Name}
		for _, s := range p.SubCategories {
			node.Subs = append(node.Subs, cat{ID: s.ID, Name: s.Name})
		}
		c.Categories = append(c.Categories, node)
	}
	body, err := xml.MarshalIndent(c, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), body...), nil
}
