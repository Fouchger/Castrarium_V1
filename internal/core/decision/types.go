// Package decision answers which releases may be grabbed for a title, in what order, and why not the others
// (docs/design/decision-engine.md). Matching and rules are step 4; this file holds what the grab service receives,
// for Developer 1 and Developer 2 to agree.
package decision

import (
	"time"

	"github.com/Fouchger/Castrarium/internal/core/media"
	"github.com/Fouchger/Castrarium/internal/core/release"
)

// Source is where a release came from, stored in download.source.
type Source string

const (
	Search      Source = "search"
	RSS         Source = "rss"
	Interactive Source = "interactive"
	Push        Source = "push"
)

// Indexer is what the indexer reported about a release.
type Indexer struct {
	ID          int // 0 when a pushed release names no configured indexer
	Title       string
	GUID        string
	DownloadURL string
	MagnetURL   string
	InfoHash    string
	InfoURL     string
	Size        int64
	PublishDate time.Time
	Seeders     *int // nil when not reported
	Leechers    *int
	Flags       int // bits of models.IndexerFlags
	TmdbID      int
	ImdbID      string
	TvdbID      int
}

// Candidate is one release being judged: its indexer facts, what its name says and what it matched.
type Candidate struct {
	Source  Source
	Indexer Indexer
	Parsed  release.Parsed
	Target  media.Target
}

// Rejection says why a candidate may not be grabbed. A temporary one holds the release as pending.
type Rejection struct {
	Reason    string
	Temporary bool
}

// Decision is the outcome for one candidate. The grab service takes approved decisions, in order. Step 4 adds each
// rule's result and the candidate's position (decision-engine.md, section 8).
type Decision struct {
	Candidate  Candidate
	Evaluated  bool        // set once the rules have run
	Rejections []Rejection // empty when no rule objected
}

// Approved reports whether the candidate may be grabbed: it matched something, the rules ran and none objected. The
// zero value is not approved.
func (d Decision) Approved() bool {
	return d.Evaluated && len(d.Rejections) == 0 && d.Candidate.Target.Matched()
}
