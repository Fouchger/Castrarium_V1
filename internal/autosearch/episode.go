package autosearch

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/jobqueue"
	"github.com/Fouchger/Castrarium/internal/mediamanage"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/tmdb"
)

// TypeSearchEpisode is autosearch.go's TypeSearchMovie, for an episode
// instead (see issue #252): search, select and grab for a single episode.
const TypeSearchEpisode = "episode:autosearch"

type episodeSearchPayload struct {
	EpisodeID   int  `json:"episodeId"`
	UserInvoked bool `json:"userInvoked,omitempty"`
}

// GrabEpisodeFunc hands a selected release to the existing episode grab
// path (internal/httpapi.GrabEpisodeRelease) -- same function-value
// indirection GrabFunc uses, and for the same reason (see autosearch.go's
// doc comment).
type GrabEpisodeFunc func(ctx context.Context, episodeID int, downloadURL, title, indexerName string) error

// EnqueueEpisode submits a search+grab task for one episode, for the periodic
// scan (cmd/server) rather than searching inline.
func EnqueueEpisode(q *jobqueue.Queue, episodeID int) error {
	return enqueueEpisode(q, episodeSearchPayload{EpisodeID: episodeID})
}

// EnqueueUserEpisodeSearch is EnqueueEpisode for a search the user asked for,
// which delay profiles do not hold back.
func EnqueueUserEpisodeSearch(q *jobqueue.Queue, episodeID int) error {
	return enqueueEpisode(q, episodeSearchPayload{EpisodeID: episodeID, UserInvoked: true})
}

func enqueueEpisode(q *jobqueue.Queue, p episodeSearchPayload) error {
	body, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("autosearch: encoding episode payload: %w", err)
	}
	return q.Enqueue(asynq.NewTask(TypeSearchEpisode, body), asynq.Unique(taskUniqueTTL))
}

// RegisterEpisodeHandler wires TypeSearchEpisode to a handler that
// searches, selects and grabs for the task's episode. Call before
// queue.Start.
func RegisterEpisodeHandler(q *jobqueue.Queue, pool *pgxpool.Pool, search SearchFunc, grab GrabEpisodeFunc) {
	q.RegisterHandler(TypeSearchEpisode, func(ctx context.Context, t *asynq.Task) error {
		var p episodeSearchPayload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return fmt.Errorf("autosearch: decoding episode payload: %w", err)
		}
		return EpisodeSearcher{Pool: pool, Search: search}.searchAndGrab(ctx, p, grab)
	})
}

// EpisodeSearcher is what searching for episodes needs.
type EpisodeSearcher struct {
	Pool   *pgxpool.Pool
	Search SearchFunc
}

// fillRuntimes fetches the episode lengths of a season synced before they
// were kept. TMDB being away leaves them unknown.
func (s EpisodeSearcher) fillRuntimes(ctx context.Context, season []models.Episode) {
	missing := false
	for _, e := range season {
		missing = missing || e.Runtime == 0
	}
	if !missing {
		return
	}
	series, err := db.GetSeriesLibraryEntry(ctx, s.Pool, season[0].SeriesID)
	if err != nil {
		return
	}
	details, err := tmdb.GetTvSeasonDetails(series.TmdbID, season[0].SeasonNumber)
	if err != nil {
		applog.Warnf("AutoSearch", "episode lengths of %q: %v", series.Title, err)
		return
	}
	minutes := map[int]int{}
	for _, e := range details.Episodes {
		minutes[e.EpisodeNumber] = e.Runtime
	}
	for i, e := range season {
		if n := minutes[e.EpisodeNumber]; e.Runtime == 0 && n > 0 {
			season[i].Runtime = n
			if err := db.SetEpisodeRuntime(ctx, s.Pool, e.ID, n); err != nil {
				applog.Warnf("AutoSearch", "saving an episode length of %q: %v", series.Title, err)
			}
		}
	}
}

// context gathers what an episode's releases are judged against.
func (s EpisodeSearcher) context(ctx context.Context, episode models.Episode) (EpisodeContext, error) {
	m := EpisodeContext{Episode: episode}
	tags, err := db.SeriesTagIDs(ctx, s.Pool, episode.SeriesID)
	if err != nil {
		return m, err
	}
	if m.Rules, err = loadRules(ctx, s.Pool, models.MediaSeries, tags); err != nil {
		return m, err
	}
	if m.Season, err = db.ListSeasonEpisodes(ctx, s.Pool, episode.SeriesID, episode.SeasonNumber); err != nil {
		return m, err
	}
	if series, err := db.GetSeriesLibraryEntry(ctx, s.Pool, episode.SeriesID); err == nil && series.RootFolder != "" {
		m.FreeSpace = mediamanage.FreeSpace(series.RootFolder)
	}
	if len(m.Season) > 0 && episode.Profile.UsesRuntime() {
		s.fillRuntimes(ctx, m.Season)
		for _, e := range m.Season {
			if e.ID == episode.ID {
				m.Episode.Runtime = e.Runtime
			}
		}
	}
	if episode.SeasonNumber == 1 && len(m.Season) > 0 {
		m.FirstAired = m.Season[0].AirDate
	}
	return m, nil
}

// search asks every enabled indexer.
func (s EpisodeSearcher) search(ctx context.Context, query string) ([]Candidate, []IndexerFailure, error) {
	list, err := db.ListIndexers(ctx, s.Pool)
	if err != nil {
		return nil, nil, fmt.Errorf("listing indexers: %w", err)
	}
	var candidates []Candidate
	failures := []IndexerFailure{}
	for _, ix := range list {
		if !ix.Enabled {
			continue
		}
		releases, err := s.Search(ctx, ix, query, nil)
		if err != nil {
			// One indexer being down shouldn't fail the whole search.
			applog.Warnf("AutoSearch", "searching %s for %q: %v", ix.Name, query, err)
			failures = append(failures, IndexerFailure{IndexerName: ix.Name, Error: err.Error()})
			continue
		}
		minSeeders := db.DefaultMinimumSeeders
		if ix.MinimumSeeders != nil {
			minSeeders = *ix.MinimumSeeders
		}
		for _, r := range releases {
			candidates = append(candidates, Candidate{
				Release: r, IndexerID: ix.ID, IndexerName: ix.Name,
				Protocol: ix.Protocol, IndexerPriority: ix.Priority,
				MinimumSeeders: minSeeders,
			})
		}
	}
	return candidates, failures, nil
}

// Decisions searches every enabled indexer for an episode and judges what is
// found, for both an automatic and an interactive search.
func (s EpisodeSearcher) Decisions(ctx context.Context, episode models.Episode, userInvoked bool) ([]Decision, []IndexerFailure, error) {
	m, err := s.context(ctx, episode)
	if err != nil {
		return nil, nil, fmt.Errorf("reading %q: %w", episode.SeriesTitle, err)
	}
	m.UserInvoked = userInvoked
	// SxxEyy, the way a person searching for one specific episode would
	// type it -- an indexer that does season-pack results for this show
	// will typically still surface them against this same query.
	candidates, failures, err := s.search(ctx, fmt.Sprintf("%s S%02dE%02d", episode.SeriesTitle, episode.SeasonNumber, episode.EpisodeNumber))
	if err != nil {
		return nil, nil, err
	}
	return DecideEpisode(m, candidates), failures, nil
}

// SeasonDecision is a release of a season and the episode grabbing it is
// recorded against.
type SeasonDecision struct {
	Decision
	EpisodeID int
}

// SeasonDecisions is the interactive search of a whole season. Each release is
// judged for the episode it names, else the first one still wanted.
func (s EpisodeSearcher) SeasonDecisions(ctx context.Context, season []models.Episode) ([]SeasonDecision, []IndexerFailure, error) {
	if len(season) == 0 {
		return nil, []IndexerFailure{}, nil
	}
	wanted := season[0]
	for _, e := range season {
		if e.Monitored && !e.HasFile {
			wanted = e
			break
		}
	}
	m, err := s.context(ctx, wanted)
	if err != nil {
		return nil, nil, fmt.Errorf("reading %q: %w", wanted.SeriesTitle, err)
	}
	m.UserInvoked = true
	candidates, failures, err := s.search(ctx, fmt.Sprintf("%s S%02d", wanted.SeriesTitle, wanted.SeasonNumber))
	if err != nil {
		return nil, nil, err
	}

	now := time.Now()
	decisions := make([]Decision, len(candidates))
	targets := map[string]int{}
	for i, c := range candidates {
		one := m
		for _, e := range m.Season {
			if matched, pack := episodeMatches(e.SeasonNumber, e.EpisodeNumber, c.Release.Title); matched && !pack {
				one.Episode = e
				break
			}
		}
		decisions[i] = one.decide(c, now)
		targets[fmt.Sprintf("%d %s", c.IndexerID, c.Release.Title)] = one.Episode.ID
	}
	m.sort(decisions, now)
	out := make([]SeasonDecision, len(decisions))
	for i, d := range decisions {
		out[i] = SeasonDecision{Decision: d, EpisodeID: targets[fmt.Sprintf("%d %s", d.IndexerID, d.Release.Title)]}
	}
	return out, failures, nil
}

func (s EpisodeSearcher) searchAndGrab(ctx context.Context, p episodeSearchPayload, grab GrabEpisodeFunc) error {
	episode, err := db.GetEpisodeByID(ctx, s.Pool, p.EpisodeID)
	if err != nil {
		return fmt.Errorf("autosearch: loading episode %d: %w", p.EpisodeID, err)
	}
	// An episode that already has a file is still worth searching when that
	// file's quality is below its series' cutoff (#263).
	if !episode.Monitored || (episode.HasFile && !episode.Profile.CutoffUnmet(episode.FileQuality)) {
		// Not an error — the file may have arrived, monitoring been turned
		// off, or the cutoff already met, between enqueue and this task
		// actually running.
		applog.Infof("AutoSearch", "skipping %s S%02dE%02d: no longer wanted", episode.SeriesTitle, episode.SeasonNumber, episode.EpisodeNumber)
		return nil
	}
	if episode.HasFile && !models.QualityKnown(episode.FileQuality) {
		applog.Infof("AutoSearch", "skipping %s S%02dE%02d: the quality of its file is unknown, so it is replaced only by hand", episode.SeriesTitle, episode.SeasonNumber, episode.EpisodeNumber)
		return nil
	}
	decisions, _, err := s.Decisions(ctx, episode, p.UserInvoked)
	if err != nil {
		return fmt.Errorf("autosearch: %w", err)
	}
	for _, d := range decisions {
		if !d.Approved() {
			continue
		}
		url := d.Release.DownloadURL
		if url == "" {
			url = d.Release.MagnetURL
		}
		if err := grab(ctx, p.EpisodeID, url, d.Release.Title, d.IndexerName); err != nil {
			return fmt.Errorf("autosearch: grabbing %q from %s: %w", d.Release.Title, d.IndexerName, err)
		}
		applog.Infof("AutoSearch", "grabbed %q from %s for %s S%02dE%02d: quality %s, %d seeders, %d leechers, indexer priority %d (won over %d other candidate(s))",
			d.Release.Title, d.IndexerName, episode.SeriesTitle, episode.SeasonNumber, episode.EpisodeNumber, d.Quality, deref(d.Release.Seeders), deref(d.Release.Leechers), d.IndexerPriority, len(decisions)-1)
		return nil
	}
	applog.Infof("AutoSearch", "no approved release for %s S%02dE%02d (%d found)", episode.SeriesTitle, episode.SeasonNumber, episode.EpisodeNumber, len(decisions))
	return nil
}
