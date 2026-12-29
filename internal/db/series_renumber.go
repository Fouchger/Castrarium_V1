package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// EpisodeNumbering is what one episode row is renumbered to. An empty Title or AirDate keeps what the row has.
type EpisodeNumbering struct {
	EpisodeID, Season, Number, Absolute, TvdbID int
	Title, AirDate                              string
}

// RenumberSeries moves a series' episode rows to other season and episode numbers in place (#629), so that their files,
// history and monitoring stay with them. Episodes not named keep their numbers. One of those which holds a wanted number
// gives way if it has no file and no download on the way, and its row is removed. Otherwise nothing changes and the ids
// of those which do not give way are returned, for the user to resolve.
//
// A season made to receive episodes is monitored if any of them came from a monitored one, and a season which the move
// leaves empty is removed. A renumbered series is marked as TVDB numbered, which its refresh then reads. convertRequests
// rewrites the season numbers of its requests too (#684).
func RenumberSeries(ctx context.Context, pool *pgxpool.Pool, seriesID int, to []EpisodeNumbering, convertRequests bool) (blocked []int, err error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) // does nothing once committed

	type slot struct{ season, number int }
	type row struct {
		slot
		seasonID  int
		monitored bool // the season's
		keep      bool // it has a file or a download on the way
	}
	rows, err := tx.Query(ctx, `
		SELECT e.id, s.season_number, e.episode_number, s.id, s.monitored, e.has_file OR `+pendingGrab+`
		FROM episode e JOIN season s ON s.id = e.season_id
		WHERE s.series_id = $1
		ORDER BY s.season_number, e.episode_number
		FOR UPDATE`, seriesID)
	if err != nil {
		return nil, err
	}
	current, order := map[int]row{}, []int{}
	for rows.Next() {
		var id int
		var r row
		if err := rows.Scan(&id, &r.season, &r.number, &r.seasonID, &r.monitored, &r.keep); err != nil {
			return nil, err
		}
		current[id], order = r, append(order, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	moving, wanted := map[int]bool{}, map[slot]bool{}
	monitored := map[int]bool{} // by new season number
	var ids, left []int         // the moving rows, and the seasons they leave
	requested := map[int]map[int]bool{}
	for _, n := range to {
		r, ok := current[n.EpisodeID]
		target := slot{n.Season, n.Number}
		if !ok || moving[n.EpisodeID] || wanted[target] {
			return nil, fmt.Errorf("renumbering series %d: episode %d to %dx%02d is unknown or named twice",
				seriesID, n.EpisodeID, n.Season, n.Number)
		}
		moving[n.EpisodeID], wanted[target] = true, true
		monitored[n.Season] = monitored[n.Season] || r.monitored
		if requested[r.season] == nil {
			requested[r.season] = map[int]bool{}
		}
		requested[r.season][n.Season] = true
		ids, left = append(ids, n.EpisodeID), append(left, r.seasonID)
	}
	var replaced []int
	for _, id := range order {
		switch r := current[id]; {
		case moving[id] || !wanted[r.slot]:
		case r.keep:
			blocked = append(blocked, id)
		default:
			replaced = append(replaced, id)
		}
	}
	if len(blocked) > 0 || len(to) == 0 {
		return blocked, nil
	}

	if err := removeEpisodes(ctx, tx, replaced); err != nil {
		return nil, err
	}
	// Numbers no episode has, so that two can swap within the unique (season, number).
	if _, err := tx.Exec(ctx, `UPDATE episode SET episode_number = -id WHERE id = ANY($1)`, ids); err != nil {
		return nil, err
	}
	seasons := map[int]int{} // number to id
	for number, on := range monitored {
		var id int
		if err := tx.QueryRow(ctx, `
			INSERT INTO season (series_id, season_number, monitored) VALUES ($1, $2, $3)
			ON CONFLICT (series_id, season_number) DO UPDATE SET season_number = EXCLUDED.season_number
			RETURNING id`, seriesID, number, on).Scan(&id); err != nil {
			return nil, err
		}
		seasons[number] = id
	}
	for _, n := range to {
		if _, err := tx.Exec(ctx, `
			UPDATE episode SET season_id = $2, episode_number = $3, absolute_number = $4, tvdb_id = $5,
				title = COALESCE(NULLIF($6, ''), title), air_date = COALESCE(NULLIF($7, '')::date, air_date)
			WHERE id = $1`,
			n.EpisodeID, seasons[n.Season], n.Number, n.Absolute, n.TvdbID, n.Title, n.AirDate); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM season s WHERE s.id = ANY($1) AND NOT EXISTS (SELECT 1 FROM episode WHERE season_id = s.id)`,
		left); err != nil {
		return nil, err
	}
	if convertRequests {
		if err := renumberRequests(ctx, tx, seriesID, requested); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE series_library SET numbering = 'tvdb' WHERE id = $1`, seriesID); err != nil {
		return nil, err
	}
	return nil, tx.Commit(ctx)
}
