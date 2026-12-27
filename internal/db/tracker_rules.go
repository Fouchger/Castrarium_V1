package db

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Share-limit actions a TrackerRule can take once its limit is crossed
// (#390).
const (
	ShareLimitActionPause  = "pause"
	ShareLimitActionRemove = "remove"
)

// TrackerRule is one row of tracker_rules: a per-indexer ratio/seeding-time
// limit, the share-limit engine's (#390) own equivalent of qBittorrent's
// per-category limits (see internal/qbittorrent's Category), but able to
// check cross-seed's match records before ever removing data a torrent on
// another tracker still needs.
type TrackerRule struct {
	ID                      int      `json:"id"`
	IndexerID               int      `json:"indexerId"`
	RatioLimit              *float64 `json:"ratioLimit,omitempty"`
	SeedingTimeLimitMinutes *int     `json:"seedingTimeLimitMinutes,omitempty"`
	ShareLimitAction        string   `json:"shareLimitAction"`
}

// ListTrackerRules returns every configured per-tracker share-limit rule,
// for the share-limit engine's periodic scan and for Settings > Grabber >
// Share-limit Rules.
func ListTrackerRules(ctx context.Context, pool *pgxpool.Pool) ([]TrackerRule, error) {
	rows, err := pool.Query(ctx, `SELECT id, indexer_id, ratio_limit, seeding_time_limit_minutes, share_limit_action FROM tracker_rules`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rules []TrackerRule
	for rows.Next() {
		var r TrackerRule
		if err := rows.Scan(&r.ID, &r.IndexerID, &r.RatioLimit, &r.SeedingTimeLimitMinutes, &r.ShareLimitAction); err != nil {
			return nil, err
		}
		rules = append(rules, r)
	}
	return rules, rows.Err()
}

// UpsertTrackerRule creates or replaces the rule for r.IndexerID.
func UpsertTrackerRule(ctx context.Context, pool *pgxpool.Pool, r TrackerRule) error {
	_, err := pool.Exec(ctx,
		`INSERT INTO tracker_rules (indexer_id, ratio_limit, seeding_time_limit_minutes, share_limit_action)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (indexer_id) DO UPDATE SET
		   ratio_limit = EXCLUDED.ratio_limit,
		   seeding_time_limit_minutes = EXCLUDED.seeding_time_limit_minutes,
		   share_limit_action = EXCLUDED.share_limit_action`,
		r.IndexerID, r.RatioLimit, r.SeedingTimeLimitMinutes, r.ShareLimitAction,
	)
	return err
}

// DeleteTrackerRule removes indexerID's rule, if any.
func DeleteTrackerRule(ctx context.Context, pool *pgxpool.Pool, indexerID int) error {
	_, err := pool.Exec(ctx, `DELETE FROM tracker_rules WHERE indexer_id = $1`, indexerID)
	return err
}
