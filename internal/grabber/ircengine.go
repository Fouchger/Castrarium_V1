package grabber

import (
	"context"
	"log"
	"regexp"
	"strings"

	"github.com/Fouchger/Castrarium/internal/cardigann"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/grabber/irc"
	"github.com/Fouchger/Castrarium/internal/models"
)

// StartIRCEngine connects to every enabled irc_definitions row (#391) and
// grabs a release the instant one of its irc_filters matches an announce.
// Each tracker gets its own persistent connection, run in its own
// goroutine, for the life of the process; a failed connection reconnects
// with backoff (see internal/grabber/irc).
func (a *App) StartIRCEngine(ctx context.Context) {
	definitions, err := db.ListIrcDefinitions(ctx, a.DB)
	if err != nil {
		log.Printf("grabber: irc: listing definitions: %v", err)
		return
	}
	filtersByDefinition, err := db.ListAllEnabledIrcFilters(ctx, a.DB)
	if err != nil {
		log.Printf("grabber: irc: listing filters: %v", err)
		return
	}

	for _, def := range definitions {
		if !def.Enabled {
			continue
		}
		pattern, err := regexp.Compile(def.AnnouncePattern)
		if err != nil {
			log.Printf("grabber: irc: %q has an invalid announce_pattern: %v", def.Name, err)
			continue
		}
		def := def
		filters := filtersByDefinition[def.ID]
		cfg := irc.Config{
			Server:        def.Server,
			Port:          def.Port,
			TLS:           def.TLS,
			Channel:       def.Channel,
			Nick:          def.Nick,
			InviteCommand: def.InviteCommand,
		}
		go irc.Run(ctx, cfg, func(line string) {
			a.handleIRCAnnounce(ctx, def, pattern, filters, line)
		})
	}
}

// handleIRCAnnounce parses one announce line with def's pattern (named
// groups "title" and "url" are required; "size" is optional, in bytes),
// matches it against def's filters, and grabs the first match.
func (a *App) handleIRCAnnounce(ctx context.Context, def db.IrcDefinition, pattern *regexp.Regexp, filters []db.IrcFilter, line string) {
	groups := namedGroups(pattern, line)
	title, hasTitle := groups["title"]
	downloadURL, hasURL := groups["url"]
	if !hasTitle || !hasURL || title == "" || downloadURL == "" {
		return
	}
	size := parseSizeBytes(groups["size"])

	for _, f := range filters {
		if !ircFilterMatches(f, title, size) {
			continue
		}
		log.Printf("grabber: irc: %q matched filter %q on %s", title, f.Name, def.Name)
		if err := a.grabIRCRelease(ctx, def, title, downloadURL, f.Category); err != nil {
			log.Printf("grabber: irc: grabbing %q: %v", title, err)
		}
		return // first matching filter wins, same as autobrr's own semantics
	}
}

func ircFilterMatches(f db.IrcFilter, title string, size int64) bool {
	if f.MatchPattern != "" {
		matched, err := regexp.MatchString(f.MatchPattern, title)
		if err != nil || !matched {
			return false
		}
	}
	if f.MinSizeBytes != nil && size > 0 && size < *f.MinSizeBytes {
		return false
	}
	if f.MaxSizeBytes != nil && size > 0 && size > *f.MaxSizeBytes {
		return false
	}
	return true
}

// grabIRCRelease hands the announced release to qbittorrent, branching on
// the tracker's indexer the same way the cross-seed engine does (#389):
// a login-gated Cardigann indexer needs Castrarium's own session to fetch
// the file (#384), not a plain URL qbittorrent fetches itself.
func (a *App) grabIRCRelease(ctx context.Context, def db.IrcDefinition, title, downloadURL, category string) error {
	client, err := a.qbittorrentClient(ctx)
	if err != nil {
		return err
	}

	if def.IndexerID == nil {
		return client.AddTorrent(ctx, downloadURL, category)
	}
	ix, err := db.GetIndexerByID(ctx, a.DB, *def.IndexerID)
	if err != nil || ix.Implementation != models.IndexerImplementationCardigann {
		return client.AddTorrent(ctx, downloadURL, category)
	}

	settings := cardigannSettingsOf(ix)
	cdef, err := cardigann.LoadByID(settings.CatalogID)
	if err != nil || cdef.Login == nil {
		return client.AddTorrent(ctx, downloadURL, category)
	}
	proxy, err := db.ResolveIndexerProxyConfig(ctx, a.DB, ix)
	if err != nil {
		return err
	}
	data, err := cardigann.FetchAuthenticated(ctx, cdef, settings.Config, downloadURL, proxy)
	if err != nil {
		return err
	}
	return client.AddTorrentFile(ctx, strings.ReplaceAll(title, "/", "_")+".torrent", data, category)
}

func namedGroups(pattern *regexp.Regexp, line string) map[string]string {
	match := pattern.FindStringSubmatch(line)
	if match == nil {
		return nil
	}
	groups := make(map[string]string, len(match))
	for i, name := range pattern.SubexpNames() {
		if i == 0 || name == "" {
			continue
		}
		groups[name] = match[i]
	}
	return groups
}

func parseSizeBytes(s string) int64 {
	var n int64
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int64(c-'0')
	}
	return n
}
