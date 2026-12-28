package naming

import (
	"fmt"
	"strconv"
	"strings"
)

// Movie is what a name may say about a movie.
type Movie struct {
	Title, OriginalTitle, Collection, Certification, ImdbID string
	Year, TmdbID                                            int
	// Version is above 1 for an extra copy of a movie.
	Version int
}

// VersionSuffix is what the names of an extra copy of a movie end with.
func VersionSuffix(version int) string {
	if version < 2 {
		return ""
	}
	return fmt.Sprintf(" (Version %d)", version)
}

func strconvChannels(n float64) string { return strconv.FormatFloat(n, 'f', 1, 64) }

func itoa(n int) string { return strconv.Itoa(n) }

func movieTokens(m Movie) handlers {
	h := handlers{}
	title := func(name string, value func() string) {
		h.add(name, func(t token) string { return truncate(value(), t.arg) })
	}
	title("{Movie Title}", func() string { return m.Title })
	title("{Movie CleanTitle}", func() string { return cleanTitle(m.Title) })
	title("{Movie TitleThe}", func() string { return titleThe(m.Title) })
	title("{Movie CleanTitleThe}", func() string { return cleanTitleThe(m.Title) })
	original := m.OriginalTitle
	if original == "" {
		original = m.Title
	}
	title("{Movie OriginalTitle}", func() string { return original })
	title("{Movie CleanOriginalTitle}", func() string { return cleanTitle(original) })
	title("{Movie Collection}", func() string { return m.Collection })
	title("{Movie CollectionThe}", func() string { return titleThe(m.Collection) })
	title("{Movie CleanCollectionThe}", func() string { return cleanTitleThe(m.Collection) })
	h.value("{Movie TitleFirstCharacter}", titleFirstCharacter(titleThe(m.Title)))
	h.value("{Movie Certification}", m.Certification)
	h.value("{Release Year}", itoa(m.Year))
	h.value("{ImdbId}", m.ImdbID)
	h.value("{TmdbId}", itoa(m.TmdbID))
	return h
}

// MovieFolder is the name of a movie's folder.
func (c Config) MovieFolder(m Movie) string {
	name := replaceReservedName(cleanFolderName(replaceTokens(c.MovieFolderFormat, movieTokens(m), c)))
	return truncateBytes(name, maxNameBytes-20) + VersionSuffix(m.Version)
}

// MovieFileName is the name of a movie's file, without its extension.
func (c Config) MovieFileName(m Movie, f File) string {
	if !c.RenameMovies {
		return f.originalTitle(c)
	}
	h := movieTokens(m)
	addFileTokens(h, c, f, "Radarr", true)
	h.value("{Edition Tags}", f.Edition)
	threeD := ""
	h.value("{MediaInfo 3D}", threeD)
	name := collapseSeparators(strings.TrimSpace(replaceTokens(c.StandardMovieFormat, h, c)))
	name = replaceReservedName(trailingSeparators.ReplaceAllString(name, ""))
	// Room for the version and an extension with a language, ".en.srt".
	return truncateBytes(name, maxNameBytes-30) + VersionSuffix(m.Version)
}
