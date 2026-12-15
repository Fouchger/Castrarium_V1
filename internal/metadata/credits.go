// Original Castrarium work -- not a port. Shared cast/crew/video types for #46's movie and TV
// detail pages (internal/metadata/detail.go, tv_detail.go), both fetched via TMDB's
// append_to_response=credits,videos on their respective detail endpoints.
package metadata

// CastMember is one cast credit on a movie/TV detail page.
type CastMember struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Character   string `json:"character"`
	ProfilePath string `json:"profilePath,omitempty"`
}

// CrewMember is one crew credit (director, writer, etc.) on a movie/TV detail page.
type CrewMember struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Job  string `json:"job"`
}

// Video is one video (trailer, teaser, etc.) associated with a movie/TV detail page.
type Video struct {
	Key      string `json:"key"`
	Site     string `json:"site"`
	Type     string `json:"type"`
	Official bool   `json:"official"`
}

type creditsRaw struct {
	Cast []struct {
		ID          int    `json:"id"`
		Name        string `json:"name"`
		Character   string `json:"character"`
		ProfilePath string `json:"profile_path"`
	} `json:"cast"`
	Crew []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
		Job  string `json:"job"`
	} `json:"crew"`
}

// toCast keeps only the first 10 billed cast members -- a detail page doesn't need the full
// list, and TMDB's own cast arrays can run to 50+ entries.
func (c creditsRaw) toCast() []CastMember {
	n := len(c.Cast)
	if n > 10 {
		n = 10
	}
	cast := make([]CastMember, n)
	for i := 0; i < n; i++ {
		cast[i] = CastMember{ID: c.Cast[i].ID, Name: c.Cast[i].Name, Character: c.Cast[i].Character, ProfilePath: c.Cast[i].ProfilePath}
	}
	return cast
}

func (c creditsRaw) toCrew() []CrewMember {
	crew := make([]CrewMember, len(c.Crew))
	for i, m := range c.Crew {
		crew[i] = CrewMember{ID: m.ID, Name: m.Name, Job: m.Job}
	}
	return crew
}

type videosRaw struct {
	Results []struct {
		Key      string `json:"key"`
		Site     string `json:"site"`
		Type     string `json:"type"`
		Official bool   `json:"official"`
	} `json:"results"`
}

func (v videosRaw) toVideos() []Video {
	videos := make([]Video, len(v.Results))
	for i, r := range v.Results {
		videos[i] = Video{Key: r.Key, Site: r.Site, Type: r.Type, Official: r.Official}
	}
	return videos
}
