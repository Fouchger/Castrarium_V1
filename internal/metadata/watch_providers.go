// Original Castrarium work -- not a port, though the shape mirrors TMDB's own official
// watch/providers append_to_response (the same documented API real Seerr's own
// server/models/common.ts's mapWatchProviders reads, @ seerr-team/seerr commit
// 18a90b4ed962cc56abc9087e305da5c18a3c7275, read this session) -- unlike the ratings providers
// in internal/ratings, this is TMDB's own official, documented endpoint, no attribution concern.
//
// Modification from upstream's own shape: TMDB returns every region's providers in one response
// (keyed by ISO 3166-1 country code); this resolves to a single region server-side (the region
// GetMovieDetails/GetTVShowDetails was called with) rather than shipping every country's data to
// the client for it to pick one -- #124's "Currently Streaming On" row only ever needs one.
package metadata

// WatchProvider is one streaming/purchase provider (e.g. "Netflix", "Apple TV").
type WatchProvider struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	LogoPath string `json:"logoPath,omitempty"`
}

// WatchProviders is where a title can be watched in one region, already resolved to that region
// by GetMovieDetails/GetTVShowDetails -- nil if TMDB has no data for the requested region at all.
type WatchProviders struct {
	// Link is TMDB's own watch-providers landing page for this title+region (a JustWatch
	// affiliate link) -- shown as a "more options" link, not a direct streaming link itself.
	Link     string          `json:"link,omitempty"`
	Flatrate []WatchProvider `json:"flatrate,omitempty"`
	Buy      []WatchProvider `json:"buy,omitempty"`
}

type watchProviderRaw struct {
	ProviderID   int    `json:"provider_id"`
	ProviderName string `json:"provider_name"`
	LogoPath     string `json:"logo_path"`
}

type watchProvidersRegionRaw struct {
	Link     string             `json:"link"`
	Flatrate []watchProviderRaw `json:"flatrate"`
	Buy      []watchProviderRaw `json:"buy"`
}

type watchProvidersRaw struct {
	Results map[string]watchProvidersRegionRaw `json:"results"`
}

// resolve picks region's entry (e.g. "US"), or nil if TMDB has no data for it.
func (w watchProvidersRaw) resolve(region string) *WatchProviders {
	entry, ok := w.Results[region]
	if !ok {
		return nil
	}
	return &WatchProviders{
		Link:     entry.Link,
		Flatrate: toWatchProviders(entry.Flatrate),
		Buy:      toWatchProviders(entry.Buy),
	}
}

func toWatchProviders(raw []watchProviderRaw) []WatchProvider {
	out := make([]WatchProvider, 0, len(raw))
	for _, p := range raw {
		out = append(out, WatchProvider{ID: p.ProviderID, Name: p.ProviderName, LogoPath: p.LogoPath})
	}
	return out
}
