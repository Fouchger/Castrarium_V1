package decision

import (
	"testing"

	"github.com/Fouchger/Castrarium/internal/core/media"
)

func TestApprovedNeedsAMatchAndARunOfTheRules(t *testing.T) {
	movie := Candidate{Target: media.Target{Kind: media.Movie, MovieID: 1}}
	for name, tc := range map[string]struct {
		decision Decision
		want     bool
	}{
		"zero value":       {Decision{}, false},
		"rules not run":    {Decision{Candidate: movie}, false},
		"nothing matched":  {Decision{Evaluated: true}, false},
		"no episodes":      {Decision{Candidate: Candidate{Target: media.Target{Kind: media.Series, SeriesID: 1}}, Evaluated: true}, false},
		"rejected":         {Decision{Candidate: movie, Evaluated: true, Rejections: []Rejection{{Reason: "x"}}}, false},
		"matched movie":    {Decision{Candidate: movie, Evaluated: true}, true},
		"matched episodes": {Decision{Candidate: Candidate{Target: media.Target{Kind: media.Series, SeriesID: 1, EpisodeIDs: []int{2}}}, Evaluated: true}, true},
	} {
		if got := tc.decision.Approved(); got != tc.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}
