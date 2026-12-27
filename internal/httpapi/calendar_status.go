package httpapi

import (
	"context"
	"time"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
)

// The traffic light of a calendar item (#511). An item with no light --
// not yet out and without a file -- has an empty status.
const (
	calendarDownloaded  = "downloaded"
	calendarDownloading = "downloading"
	calendarMissing     = "missing"
)

// calendarStatus is one item's light. due is whether it should be there by
// now. A download in progress wins over a file already held (an upgrade).
func calendarStatus(hasFile, downloading, due bool) string {
	switch {
	case downloading:
		return calendarDownloading
	case hasFile:
		return calendarDownloaded
	case due:
		return calendarMissing
	}
	return ""
}

type seasonKey struct{ series, season int }

type episodeKey struct{ series, season, number int }

// activeDownloads is what qbittorrent is still working on for the library.
type activeDownloads struct {
	movies   map[int]bool
	episodes map[int]bool
	seasons  map[seasonKey]bool  // season packs
	numbered map[episodeKey]bool // multi-episode releases
}

func newActiveDownloads() activeDownloads {
	return activeDownloads{map[int]bool{}, map[int]bool{}, map[seasonKey]bool{}, map[episodeKey]bool{}}
}

// addEpisodeGrab records a release grabbed for episode. A release naming no
// episode is a season pack and covers its whole season.
func (a activeDownloads) addEpisodeGrab(episode models.Episode, release string) {
	a.episodes[episode.ID] = true
	season, numbers, ok := episodeNumbers(release)
	if !ok {
		a.seasons[seasonKey{episode.SeriesID, episode.SeasonNumber}] = true
		return
	}
	for _, n := range numbers {
		a.numbered[episodeKey{episode.SeriesID, season, n}] = true
	}
}

func (a activeDownloads) hasEpisode(e models.Episode) bool {
	return a.episodes[e.ID] ||
		a.seasons[seasonKey{e.SeriesID, e.SeasonNumber}] ||
		a.numbered[episodeKey{e.SeriesID, e.SeasonNumber, e.EpisodeNumber}]
}

// activeDownloads reads the torrents still in the download categories
// (imported ones are moved out of them) and matches each to what it was
// grabbed for. Without qbittorrent nothing shows as downloading.
func (s *Server) activeDownloads(ctx context.Context) activeDownloads {
	out := newActiveDownloads()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	client, err := qbittorrentClient(ctx)
	if err != nil {
		return out
	}
	for _, category := range []string{radarrDownloadCategory, sonarrDownloadCategory} {
		torrents, err := client.ListTorrents(ctx, category)
		if err != nil {
			applog.Warnf("Calendar", "listing torrents: %v", err)
			continue
		}
		for _, t := range torrents {
			if t.State == "error" || t.State == "missingFiles" {
				continue
			}
			history, err := db.FindGrabbedHistoryByHash(ctx, s.DB, t.Hash)
			if err != nil {
				continue // not a release this app grabbed
			}
			if history.MovieID != 0 {
				out.movies[history.MovieID] = true
				continue
			}
			episode, err := db.GetEpisodeByID(ctx, s.DB, history.EpisodeID)
			if err != nil {
				continue
			}
			out.addEpisodeGrab(episode, history.SourceTitle)
		}
	}
	return out
}
