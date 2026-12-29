// Ported from Sonarr (f8e9c8e), src/NzbDrone.Core/DecisionEngine/Specifications/RawDiskSpecification.cs

package decision

import (
	"regexp"
	"slices"
)

var rawDiscPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(?:dis[ck])(?:[-_. ]\d+[-_. ])(?:(?:(?:480|720|1080|2160)[ip]|)[-_. ])?(?:Blu\-?ray)`),
	regexp.MustCompile(`(?i)(?:(?:480|720|1080|2160)[ip]|)[-_. ](?:full)[-_. ](?:Blu\-?ray)`),
	regexp.MustCompile(`(?i)(?:\d?x?M?DVD-?[R59])(?:[ ._]|$)`),
}

// RawDiscRule refuses disc images, which cannot be imported.
type RawDiscRule struct{}

func (RawDiscRule) Check(s Snapshot, c Candidate) *Rejection {
	if slices.ContainsFunc(rawDiscPatterns, func(p *regexp.Regexp) bool { return p.MatchString(c.Indexer.Title) }) {
		return reject("raw Blu-ray or DVD disc")
	}
	return nil
}
