// Original Castrarium work -- not a port of Seerr's own code, but implements the same algorithm
// real Seerr's rottentomatoes.go uses via its own dependency, the `wink-jaro-distance` npm
// package: the classic Jaro string similarity (not the Jaro-Winkler variant -- no common-prefix
// bonus), a well-defined, standard algorithm with no single canonical source to attribute.
package ratings

// jaroSimilarity returns the Jaro similarity of a and b, in [0, 1] -- 1 means identical, 0 means
// no similarity at all.
func jaroSimilarity(a, b []rune) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 1
	}
	if len(a) == 0 || len(b) == 0 {
		return 0
	}

	matchDistance := max(len(a), len(b))/2 - 1
	if matchDistance < 0 {
		matchDistance = 0
	}

	aMatches := make([]bool, len(a))
	bMatches := make([]bool, len(b))
	matches := 0

	for i := range a {
		start := max(0, i-matchDistance)
		end := min(i+matchDistance+1, len(b))
		for j := start; j < end; j++ {
			if bMatches[j] || a[i] != b[j] {
				continue
			}
			aMatches[i] = true
			bMatches[j] = true
			matches++
			break
		}
	}

	if matches == 0 {
		return 0
	}

	transpositions := 0
	k := 0
	for i := range a {
		if !aMatches[i] {
			continue
		}
		for !bMatches[k] {
			k++
		}
		if a[i] != b[k] {
			transpositions++
		}
		k++
	}
	transpositions /= 2

	m := float64(matches)
	return (m/float64(len(a)) + m/float64(len(b)) + (m-float64(transpositions))/m) / 3
}
