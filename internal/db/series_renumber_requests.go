package db

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"github.com/jackc/pgx/v5"
)

// renumberRequests rewrites the season numbers of a series' requests after its episodes moved: seasons says which
// seasons now hold the episodes of each old one. A season which is not named keeps its number.
func renumberRequests(ctx context.Context, tx pgx.Tx, seriesID int, seasons map[int]map[int]bool) error {
	var mediaID int
	err := tx.QueryRow(ctx, `SELECT m.id FROM media m JOIN series_library sl ON sl.tmdb_id = m.tmdb_id
		WHERE sl.id = $1 AND m.media_type = 'tv'`, seriesID).Scan(&mediaID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // never requested
	}
	if err != nil {
		return err
	}
	now := func(old int) []int {
		if to := seasons[old]; len(to) > 0 {
			return slices.Collect(maps.Keys(to))
		}
		return []int{old}
	}

	type status struct{ sd, uhd int }
	rows, err := tx.Query(ctx, `SELECT season_number, status, status4k FROM media_season WHERE media_id = $1`, mediaID)
	if err != nil {
		return err
	}
	converted := map[int]status{}
	var number int
	var s status
	if _, err := pgx.ForEachRow(rows, []any{&number, &s.sd, &s.uhd}, func() error {
		for _, n := range now(number) {
			converted[n] = status{max(converted[n].sd, s.sd), max(converted[n].uhd, s.uhd)}
		}
		return nil
	}); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM media_season WHERE media_id = $1`, mediaID); err != nil {
		return err
	}
	for n, s := range converted {
		if _, err := tx.Exec(ctx, `INSERT INTO media_season (media_id, season_number, status, status4k) VALUES ($1, $2, $3, $4)`,
			mediaID, n, s.sd, s.uhd); err != nil {
			return err
		}
	}

	rows, err = tx.Query(ctx, `SELECT id, seasons FROM media_request WHERE media_id = $1 AND seasons IS NOT NULL`, mediaID)
	if err != nil {
		return err
	}
	requests := map[int][]int{}
	var id int
	var raw []byte
	if _, err := pgx.ForEachRow(rows, []any{&id, &raw}, func() error {
		var old, renumbered []int
		if err := json.Unmarshal(raw, &old); err != nil {
			return err
		}
		for _, n := range old {
			renumbered = append(renumbered, now(n)...)
		}
		slices.Sort(renumbered)
		requests[id] = slices.Compact(renumbered)
		return nil
	}); err != nil {
		return err
	}
	for id, list := range requests {
		encoded, err := json.Marshal(list)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE media_request SET seasons = $2 WHERE id = $1`, id, encoded); err != nil {
			return err
		}
	}
	return nil
}
