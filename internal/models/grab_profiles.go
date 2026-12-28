// Delay and release profiles.
// Ported from Sonarr (GPL-3.0), https://github.com/Sonarr/Sonarr:
// src/NzbDrone.Core/Profiles/Delay and Profiles/Releases.
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.

package models

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// DelayProfile is Sonarr's Delay Profile. The default one has no tags and
// covers everything no other profile does.
type DelayProfile struct {
	ID                     int    `json:"id"`
	MediaType              string `json:"mediaType"`
	IsDefault              bool   `json:"isDefault"`
	Order                  int    `json:"order"`
	EnableUsenet           bool   `json:"enableUsenet"`
	EnableTorrent          bool   `json:"enableTorrent"`
	PreferredProtocol      string `json:"preferredProtocol"`
	UsenetDelay            int    `json:"usenetDelay"`
	TorrentDelay           int    `json:"torrentDelay"`
	BypassIfHighestQuality bool   `json:"bypassIfHighestQuality"`
	Tags                   []int  `json:"tags"`
}

// Validate is Sonarr's delay profile validation.
func (p DelayProfile) Validate() error {
	switch {
	case !ValidMediaType(p.MediaType):
		return fmt.Errorf("The media type must be movie or series.")
	case !p.EnableUsenet && !p.EnableTorrent:
		return fmt.Errorf("Either Usenet or Torrent must be enabled.")
	case p.PreferredProtocol != IndexerProtocolTorrent && p.PreferredProtocol != IndexerProtocolUsenet:
		return fmt.Errorf("The preferred protocol must be usenet or torrent.")
	case p.UsenetDelay < 0 || p.TorrentDelay < 0:
		return fmt.Errorf("A delay cannot be negative.")
	case !p.IsDefault && len(p.Tags) == 0:
		return fmt.Errorf("At least one tag is required.")
	}
	return nil
}

func intersects(a, b []int) bool {
	return slices.ContainsFunc(a, func(v int) bool { return slices.Contains(b, v) })
}

// BestDelayProfile is the first profile by order sharing a tag, else the
// default one. With none, everything is allowed at once.
func BestDelayProfile(profiles []DelayProfile, tags []int) DelayProfile {
	best := DelayProfile{EnableUsenet: true, EnableTorrent: true, PreferredProtocol: IndexerProtocolTorrent}
	for _, p := range profiles {
		if p.IsDefault {
			best = p
		}
	}
	found := false
	for _, p := range profiles {
		if !p.IsDefault && intersects(p.Tags, tags) && (!found || p.Order < best.Order) {
			best, found = p, true
		}
	}
	return best
}

// Enabled reports whether the protocol may be grabbed at all.
func (p DelayProfile) Enabled(protocol string) bool {
	// A saved profile enables one or both; none means there is no profile.
	if !p.EnableUsenet && !p.EnableTorrent {
		return true
	}
	if protocol == IndexerProtocolUsenet {
		return p.EnableUsenet
	}
	return p.EnableTorrent
}

// Delay is the minutes a release of the protocol must be old.
func (p DelayProfile) Delay(protocol string) int {
	if protocol == IndexerProtocolUsenet {
		return p.UsenetDelay
	}
	return p.TorrentDelay
}

// ReleaseProfile is Sonarr's Release Profile.
type ReleaseProfile struct {
	ID        int      `json:"id"`
	MediaType string   `json:"mediaType"`
	Name      string   `json:"name"`
	Enabled   bool     `json:"enabled"`
	Required  []string `json:"required"`
	Ignored   []string `json:"ignored"`
	// The two below concern series only.
	AirDateRestriction                     bool  `json:"airDateRestriction"`
	AirDateGracePeriod                     int   `json:"airDateGracePeriod"`
	AllowSeasonPackWithoutAllEpisodesAired bool  `json:"allowSeasonPackWithoutAllEpisodesAired"`
	IndexerIDs                             []int `json:"indexerIds"`
	Tags                                   []int `json:"tags"`
	ExcludedTags                           []int `json:"excludedTags"`
}

// perlTerm is a term written as a regular expression, /like this/i.
var perlTerm = regexp.MustCompile(`^/(.*)/([ims]*)$`)

func termRegexp(term string) (*regexp.Regexp, error) {
	m := perlTerm.FindStringSubmatch(term)
	if m == nil {
		return nil, nil
	}
	pattern := m[1]
	if m[2] != "" {
		pattern = "(?" + m[2] + ")" + pattern
	}
	return regexp.Compile(pattern)
}

// TermMatches is Sonarr's TermMatcherService: a case-insensitive substring,
// or a regular expression.
func TermMatches(term, title string) bool {
	if re, err := termRegexp(term); re != nil {
		return re.MatchString(title)
	} else if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(title), strings.ToLower(term))
}

// Validate is Sonarr's release profile validation.
func (p ReleaseProfile) Validate() error {
	if !ValidMediaType(p.MediaType) {
		return fmt.Errorf("The media type must be movie or series.")
	}
	terms := append(append([]string{}, p.Required...), p.Ignored...)
	if len(terms) == 0 && !p.AirDateRestriction {
		return fmt.Errorf("'Must Contain' or 'Must Not Contain' is required.")
	}
	for _, term := range terms {
		if strings.TrimSpace(term) == "" {
			return fmt.Errorf("A term cannot be empty.")
		}
		if _, err := termRegexp(term); err != nil {
			return fmt.Errorf("%s is not a valid regular expression.", term)
		}
	}
	if p.AirDateGracePeriod < -100000 || p.AirDateGracePeriod > 100000 {
		return fmt.Errorf("The grace period is out of range.")
	}
	return nil
}

// EnabledReleaseProfiles are those applying to something with these tags,
// from this indexer.
func EnabledReleaseProfiles(profiles []ReleaseProfile, tags []int, indexerID int) []ReleaseProfile {
	var out []ReleaseProfile
	for _, p := range profiles {
		if p.Enabled &&
			(len(p.Tags) == 0 || intersects(p.Tags, tags)) && !intersects(p.ExcludedTags, tags) &&
			(len(p.IndexerIDs) == 0 || slices.Contains(p.IndexerIDs, indexerID)) {
			out = append(out, p)
		}
	}
	return out
}

// TermProblems is Sonarr's ReleaseRestrictionsSpecification.
func TermProblems(profiles []ReleaseProfile, title string) []string {
	matches := func(terms []string) []string {
		var out []string
		for _, t := range terms {
			if TermMatches(t, title) {
				out = append(out, t)
			}
		}
		return out
	}
	for _, p := range profiles {
		if len(p.Required) > 0 && len(matches(p.Required)) == 0 {
			return []string{"Does not contain one of the required terms: " + strings.Join(p.Required, ", ")}
		}
	}
	for _, p := range profiles {
		if found := matches(p.Ignored); len(found) > 0 {
			return []string{"Contains these ignored terms: " + strings.Join(found, ", ")}
		}
	}
	return nil
}
