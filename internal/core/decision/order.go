// Judging and ordering releases (docs/design/decision-engine.md, sections 7 and 8). The order is deliberately not
// upstream's (#527): best quality, then most seeders over all indexers.

package decision

import (
	"cmp"
	"slices"

	"github.com/Fouchger/Castrarium/internal/models"
)

// Later groups are only checked when the earlier ones pass, as upstream does.
var ruleGroups = [][]Rule{
	{ProtocolRule{}, QualityRule{}, SizeRule{}, TermsRule{}, UpgradeDiskRule{}, QueueRule{}, RawDiscRule{}, SampleRule{},
		HardcodedSubsRule{}, SeedersRule{}, MultiSeasonRule{}, FullSeasonRule{}, AirDateRule{}, MonitoredRule{}},
	{BlocklistRule{}, AlreadyImportedRule{}},
	{ProperRule{}, DelayRule{}, FreeSpaceRule{}},
}

// Judge runs the rules over a candidate which matched. One which did not is returned with why.
func Judge(s Snapshot, c Candidate, unmatched *Rejection) Decision {
	d := Decision{Candidate: c, Evaluated: true}
	if unmatched != nil || !c.Target.Matched() {
		if unmatched == nil {
			unmatched = reject("not matched to the library")
		}
		d.Rejections = []Rejection{*unmatched}
		return d
	}
	for _, group := range ruleGroups {
		for _, rule := range group {
			if r := rule.Check(s, c); r != nil {
				d.Rejections = append(d.Rejections, *r)
			}
		}
		if len(d.Rejections) > 0 {
			break
		}
	}
	return d
}

// Order sorts decisions of one title, the preferred first.
func Order(s Snapshot, decisions []Decision) {
	slices.SortStableFunc(decisions, func(a, b Decision) int { return -s.compare(a.Candidate, b.Candidate) })
}

// compare is positive when a is preferred.
func (s Snapshot) compare(a, b Candidate) int {
	seeders := func(n *int) int {
		if n == nil {
			return 0
		}
		return *n
	}
	pa, pb := s.protocol(a), s.protocol(b)
	c := cmp.Or(
		cmp.Compare(flag(a.Target.Matched()), flag(b.Target.Matched())),
		cmp.Compare(s.Profile.Rank(a.Parsed.Quality.Name), s.Profile.Rank(b.Parsed.Quality.Name)),
		s.revision(offered(a), offered(b)),
		cmp.Compare(flag(pa == s.Delay.PreferredProtocol), flag(pb == s.Delay.PreferredProtocol)),
	)
	if pa == models.IndexerProtocolTorrent && pb == models.IndexerProtocolTorrent {
		c = cmp.Or(c,
			cmp.Compare(seeders(a.Indexer.Seeders), seeders(b.Indexer.Seeders)),
			cmp.Compare(seeders(a.Indexer.Leechers), seeders(b.Indexer.Leechers)))
	}
	size := func(c Candidate) int64 {
		runtime := 0
		for _, item := range s.covered(c) {
			runtime += item.Runtime
		}
		return s.Profile.PreferredSizeScore(c.Parsed.Quality.Name, c.Indexer.Size, runtime)
	}
	return cmp.Or(c,
		// A lower number is a higher priority.
		cmp.Compare(s.Indexers[b.Indexer.ID].Priority, s.Indexers[a.Indexer.ID].Priority),
		// A season pack before single episodes of equal standing.
		cmp.Compare(flag(a.Parsed.FullSeason), flag(b.Parsed.FullSeason)),
		cmp.Compare(size(a), size(b)))
}

// Take lists the approved decisions in order, leaving out those which deliver something already taken.
func Take(ordered []Decision) []Decision {
	var out []Decision
	movies, episodes := map[int]bool{}, map[int]bool{}
	for _, d := range ordered {
		t := d.Candidate.Target
		if !d.Approved() || t.MovieID > 0 && movies[t.MovieID] ||
			slices.ContainsFunc(t.EpisodeIDs, func(id int) bool { return episodes[id] }) {
			continue
		}
		if t.MovieID > 0 {
			movies[t.MovieID] = true
		}
		for _, id := range t.EpisodeIDs {
			episodes[id] = true
		}
		out = append(out, d)
	}
	return out
}
