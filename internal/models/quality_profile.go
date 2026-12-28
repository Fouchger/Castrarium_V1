// Ported from Sonarr (GPL-3.0), https://github.com/Sonarr/Sonarr:
// src/NzbDrone.Core/Profiles/Qualities and
// DecisionEngine/Specifications/AcceptableSizeSpecification.cs.
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.

package models

import (
	"fmt"
	"slices"
	"strings"
)

// The libraries a profile can belong to.
const (
	MediaMovie  = "movie"
	MediaSeries = "series"
)

// ValidMediaType reports whether s names a library.
func ValidMediaType(s string) bool { return s == MediaMovie || s == MediaSeries }

// QualityItem is one row of a profile: a quality, or a named group of
// qualities that rank equally. Sizes are MB per minute of runtime; nil is no
// limit.
type QualityItem struct {
	Quality       string        `json:"quality,omitempty"`
	Name          string        `json:"name,omitempty"`
	Allowed       bool          `json:"allowed"`
	MinSize       *float64      `json:"minSize,omitempty"`
	MaxSize       *float64      `json:"maxSize,omitempty"`
	PreferredSize *float64      `json:"preferredSize,omitempty"`
	Items         []QualityItem `json:"items,omitempty"`
}

// Label is the item's name: the group's, else the quality's.
func (i QualityItem) Label() string {
	if i.Quality != "" {
		return i.Quality
	}
	return i.Name
}

// QualityProfile is Sonarr's Quality Profile. Items are ordered worst first.
type QualityProfile struct {
	ID             int    `json:"id"`
	MediaType      string `json:"mediaType"`
	Name           string `json:"name"`
	UpgradeAllowed bool   `json:"upgradeAllowed"`
	// Cutoff is the Label of the item upgrading stops at.
	Cutoff    string        `json:"cutoff"`
	IsDefault bool          `json:"isDefault"`
	Items     []QualityItem `json:"items"`
	// InUse counts what has the profile, which then cannot be deleted.
	InUse int `json:"inUse"`
}

// find returns the position of a quality and the row holding its sizes.
func (p QualityProfile) find(quality string) (int, QualityItem, bool) {
	if quality == "" {
		quality = "Unknown"
	}
	for i, item := range p.Items {
		if strings.EqualFold(item.Quality, quality) {
			return i, item, true
		}
		for _, member := range item.Items {
			if strings.EqualFold(member.Quality, quality) {
				member.Allowed = item.Allowed
				return i, member, true
			}
		}
	}
	return 0, QualityItem{}, false
}

// Rank is how preferred the profile holds a quality: higher is better,
// grouped qualities are equal, and 0 is a quality it does not list.
func (p QualityProfile) Rank(quality string) int {
	i, _, ok := p.find(quality)
	if !ok {
		return 0
	}
	return i + 1
}

// Allowed reports whether the quality is wanted.
func (p QualityProfile) Allowed(quality string) bool {
	_, item, ok := p.find(quality)
	return ok && item.Allowed
}

// SizeLimits is the row holding a quality's size limits.
func (p QualityProfile) SizeLimits(quality string) QualityItem {
	_, item, _ := p.find(quality)
	return item
}

// cutoffRank is where upgrading stops: the cutoff, or the lowest wanted
// quality when upgrades are off.
func (p QualityProfile) cutoffRank() int {
	if !p.UpgradeAllowed {
		i := slices.IndexFunc(p.Items, func(item QualityItem) bool { return item.Allowed })
		return i + 1
	}
	for i, item := range p.Items {
		if strings.EqualFold(item.Label(), p.Cutoff) {
			return i + 1
		}
	}
	return 0
}

// CutoffUnmet reports whether a file of this quality may still be upgraded.
func (p QualityProfile) CutoffUnmet(fileQuality string) bool {
	return p.Rank(fileQuality) < p.cutoffRank()
}

// HighestAllowedRank is the rank of the best wanted item.
func (p QualityProfile) HighestAllowedRank() int {
	for i := len(p.Items) - 1; i >= 0; i-- {
		if p.Items[i].Allowed {
			return i + 1
		}
	}
	return 0
}

const (
	// The top of Sonarr's size sliders, in MB per minute.
	maxSizePerMinute = 1000
	bytesPerMB       = 1 << 20
)

// Validate is Sonarr's profile validation. It also checks that every quality
// is listed exactly once.
func (p QualityProfile) Validate() error {
	if !ValidMediaType(p.MediaType) {
		return fmt.Errorf("The media type must be movie or series.")
	}
	if strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("Name is required.")
	}
	var seen, labels []string
	anyAllowed := false
	for _, item := range p.Items {
		label := strings.ToLower(item.Label())
		if label == "" {
			return fmt.Errorf("Every group needs a name.")
		}
		if slices.Contains(labels, label) {
			return fmt.Errorf("%q is used twice.", item.Label())
		}
		labels = append(labels, label)
		anyAllowed = anyAllowed || item.Allowed
		members := item.Items
		if item.Quality != "" {
			members = []QualityItem{item}
		} else if len(members) == 0 {
			return fmt.Errorf("The group %q is empty.", item.Name)
		}
		for _, m := range members {
			if !slices.Contains(QualityLadder, m.Quality) || slices.Contains(seen, m.Quality) {
				return fmt.Errorf("Every quality must be listed exactly once.")
			}
			seen = append(seen, m.Quality)
			if err := m.validateSizes(); err != nil {
				return err
			}
		}
	}
	if len(seen) != len(QualityLadder) {
		return fmt.Errorf("Every quality must be listed exactly once.")
	}
	if !anyAllowed {
		return fmt.Errorf("Must have at least one allowed quality.")
	}
	if p.UpgradeAllowed {
		i := p.cutoffRank() - 1
		if i < 0 || !p.Items[i].Allowed {
			return fmt.Errorf("Cutoff must be an allowed quality or group.")
		}
	}
	return nil
}

func (i QualityItem) validateSizes() error {
	for _, v := range []*float64{i.MinSize, i.MaxSize, i.PreferredSize} {
		if v != nil && (*v < 0 || *v > maxSizePerMinute) {
			return fmt.Errorf("%s: sizes must be between 0 and %d.", i.Quality, maxSizePerMinute)
		}
	}
	low, high := 0.0, float64(maxSizePerMinute)
	if i.MinSize != nil {
		low = *i.MinSize
	}
	if i.MaxSize != nil && *i.MaxSize > 0 {
		high = *i.MaxSize
	}
	if low > high || i.PreferredSize != nil && (*i.PreferredSize < low || *i.PreferredSize > high) {
		return fmt.Errorf("%s: sizes must run minimum, preferred, maximum.", i.Quality)
	}
	return nil
}

// UsesRuntime reports whether judging a release needs to know the runtime.
func (p QualityProfile) UsesRuntime() bool {
	uses := func(i QualityItem) bool {
		return i.MinSize != nil && *i.MinSize > 0 || i.MaxSize != nil && *i.MaxSize > 0 || i.PreferredSize != nil
	}
	return slices.ContainsFunc(p.Items, func(i QualityItem) bool { return uses(i) || slices.ContainsFunc(i.Items, uses) })
}

// HasSizeLimit reports whether the quality has a minimum or maximum.
func (p QualityProfile) HasSizeLimit(quality string) bool {
	item := p.SizeLimits(quality)
	return item.MinSize != nil && *item.MinSize > 0 || item.MaxSize != nil && *item.MaxSize > 0
}

// SizeProblem is Sonarr's AcceptableSizeSpecification: why a release of this
// size may not be grabbed, else "". runtime is the minutes of what it holds,
// all episodes of a season pack together. A release of unknown size passes.
func (p QualityProfile) SizeProblem(quality string, size int64, runtime int) string {
	if size <= 0 || !p.HasSizeLimit(quality) {
		return ""
	}
	if runtime <= 0 {
		return "Runtime is 0, unable to validate size until it is available"
	}
	item := p.SizeLimits(quality)
	if item.MinSize != nil {
		if low := int64(*item.MinSize * bytesPerMB * float64(runtime)); size < low {
			return fmt.Sprintf("%s is smaller than minimum allowed %s (for %dmin)", FormatSize(size), FormatSize(low), runtime)
		}
	}
	if item.MaxSize != nil && *item.MaxSize > 0 {
		if high := int64(*item.MaxSize * bytesPerMB * float64(runtime)); size > high {
			return fmt.Sprintf("%s is larger than maximum allowed %s (for %dmin)", FormatSize(size), FormatSize(high), runtime)
		}
	}
	return ""
}

// PreferredSizeScore orders releases of equal standing, higher first: the
// closest to the preferred size, else the largest, to the nearest 200 MB.
func (p QualityProfile) PreferredSizeScore(quality string, size int64, runtime int) int64 {
	const step = 200 * bytesPerMB
	round := func(n int64) int64 { return (n + step/2) / step }
	if preferred := p.SizeLimits(quality).PreferredSize; preferred != nil && runtime > 0 {
		off := size - int64(*preferred*bytesPerMB*float64(runtime))
		if off < 0 {
			off = -off
		}
		return -round(off)
	}
	return round(size)
}

// FormatSize is Sonarr's SizeSuffix.
func FormatSize(n int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	v, i := float64(n), 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", v), ".0") + " " + units[i]
}

// SchemaItems is the starting list of a new profile: every quality, the WEB
// ones of a resolution grouped as Sonarr groups them, none allowed.
func SchemaItems() []QualityItem {
	var out []QualityItem
	for i := 0; i < len(QualityLadder); i++ {
		q := QualityLadder[i]
		if res, ok := strings.CutPrefix(q, "WEBRip-"); ok && i+1 < len(QualityLadder) && QualityLadder[i+1] == "WEBDL-"+res {
			out = append(out, QualityItem{Name: "WEB " + res, Items: []QualityItem{{Quality: q}, {Quality: QualityLadder[i+1]}}})
			i++
			continue
		}
		out = append(out, QualityItem{Quality: q})
	}
	return out
}

// CutoffProfile is a profile wanting cutoff and everything better, upgrading
// until cutoff: what a profile was before it listed its qualities.
func CutoffProfile(cutoff string) QualityProfile {
	p := QualityProfile{UpgradeAllowed: true, Cutoff: cutoff}
	for rank, q := range QualityLadder {
		p.Items = append(p.Items, QualityItem{Quality: q, Allowed: rank >= QualityRank(cutoff)})
	}
	return p
}
