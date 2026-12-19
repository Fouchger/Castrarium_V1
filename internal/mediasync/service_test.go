package mediasync

import (
	"testing"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediaservers"
)

func TestPromote(t *testing.T) {
	tests := []struct {
		name                    string
		current, incoming, want db.MediaStatus
	}{
		{"unknown promotes to processing", db.MediaStatusUnknown, db.MediaStatusProcessing, db.MediaStatusProcessing},
		{"processing promotes to available", db.MediaStatusProcessing, db.MediaStatusAvailable, db.MediaStatusAvailable},
		{"available never regresses to processing", db.MediaStatusAvailable, db.MediaStatusProcessing, db.MediaStatusAvailable},
		{"equal status is unchanged", db.MediaStatusProcessing, db.MediaStatusProcessing, db.MediaStatusProcessing},
		{"pending promotes to available", db.MediaStatusPending, db.MediaStatusAvailable, db.MediaStatusAvailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := promote(tt.current, tt.incoming); got != tt.want {
				t.Errorf("promote(%v, %v) = %v, want %v", tt.current, tt.incoming, got, tt.want)
			}
		})
	}
}

func TestIsSticky(t *testing.T) {
	tests := []struct {
		status db.MediaStatus
		want   bool
	}{
		{db.MediaStatusBlocklisted, true},
		{db.MediaStatusDeleted, true},
		{db.MediaStatusAvailable, false},
		{db.MediaStatusUnknown, false},
	}
	for _, tt := range tests {
		if got := isSticky(tt.status); got != tt.want {
			t.Errorf("isSticky(%v) = %v, want %v", tt.status, got, tt.want)
		}
	}
}

func TestMovieStatus(t *testing.T) {
	tests := []struct {
		name  string
		movie mediaservers.RadarrMovie
		want  db.MediaStatus
	}{
		{"has file", mediaservers.RadarrMovie{HasFile: true}, db.MediaStatusAvailable},
		{"has file and monitored", mediaservers.RadarrMovie{HasFile: true, Monitored: true}, db.MediaStatusAvailable},
		{"monitored, no file yet", mediaservers.RadarrMovie{Monitored: true}, db.MediaStatusProcessing},
		{"unmonitored, no file", mediaservers.RadarrMovie{}, db.MediaStatusUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := movieStatus(tt.movie); got != tt.want {
				t.Errorf("movieStatus(%+v) = %v, want %v", tt.movie, got, tt.want)
			}
		})
	}
}

func TestSeasonStatus(t *testing.T) {
	tests := []struct {
		name            string
		season          mediaservers.SonarrSeason
		seriesMonitored bool
		want            db.MediaStatus
	}{
		{
			name: "fully downloaded",
			season: mediaservers.SonarrSeason{Monitored: true, Statistics: mediaservers.SonarrSeasonStatistics{
				EpisodeFileCount: 10, TotalEpisodeCount: 10,
			}},
			seriesMonitored: true, want: db.MediaStatusAvailable,
		},
		{
			name: "partially downloaded",
			season: mediaservers.SonarrSeason{Monitored: true, Statistics: mediaservers.SonarrSeasonStatistics{
				EpisodeFileCount: 3, TotalEpisodeCount: 10,
			}},
			seriesMonitored: true, want: db.MediaStatusPartiallyAvailable,
		},
		{
			name:            "monitored season and series, nothing downloaded yet",
			season:          mediaservers.SonarrSeason{Monitored: true, Statistics: mediaservers.SonarrSeasonStatistics{TotalEpisodeCount: 10}},
			seriesMonitored: true, want: db.MediaStatusProcessing,
		},
		{
			name:            "season monitored but series itself is not",
			season:          mediaservers.SonarrSeason{Monitored: true, Statistics: mediaservers.SonarrSeasonStatistics{TotalEpisodeCount: 10}},
			seriesMonitored: false, want: db.MediaStatusUnknown,
		},
		{
			name:            "unmonitored, nothing downloaded",
			season:          mediaservers.SonarrSeason{Statistics: mediaservers.SonarrSeasonStatistics{TotalEpisodeCount: 10}},
			seriesMonitored: true, want: db.MediaStatusUnknown,
		},
		{
			name:            "no episodes at all (e.g. not yet aired)",
			season:          mediaservers.SonarrSeason{Monitored: true},
			seriesMonitored: true, want: db.MediaStatusUnknown,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := seasonStatus(tt.season, tt.seriesMonitored); got != tt.want {
				t.Errorf("seasonStatus(%+v, %v) = %v, want %v", tt.season, tt.seriesMonitored, got, tt.want)
			}
		})
	}
}

func TestRollUpShowStatus(t *testing.T) {
	tests := []struct {
		name    string
		seasons []*db.Season
		is4k    bool
		want    db.MediaStatus
	}{
		{
			name: "every non-special season available",
			seasons: []*db.Season{
				{SeasonNumber: 0, Status: db.MediaStatusUnknown},
				{SeasonNumber: 1, Status: db.MediaStatusAvailable},
				{SeasonNumber: 2, Status: db.MediaStatusAvailable},
			},
			want: db.MediaStatusAvailable,
		},
		{
			name: "one season only partially available",
			seasons: []*db.Season{
				{SeasonNumber: 1, Status: db.MediaStatusAvailable},
				{SeasonNumber: 2, Status: db.MediaStatusPartiallyAvailable},
			},
			want: db.MediaStatusPartiallyAvailable,
		},
		{
			name: "one season processing, none available yet",
			seasons: []*db.Season{
				{SeasonNumber: 1, Status: db.MediaStatusProcessing},
				{SeasonNumber: 2, Status: db.MediaStatusUnknown},
			},
			want: db.MediaStatusProcessing,
		},
		{
			name:    "no seasons tracked at all",
			seasons: nil,
			want:    db.MediaStatusUnknown,
		},
		{
			name: "only season 0 (specials) tracked -- excluded, so unknown",
			seasons: []*db.Season{
				{SeasonNumber: 0, Status: db.MediaStatusAvailable},
			},
			want: db.MediaStatusUnknown,
		},
		{
			name: "4k track rolls up independently of the standard track",
			seasons: []*db.Season{
				{SeasonNumber: 1, Status: db.MediaStatusAvailable, Status4K: db.MediaStatusProcessing},
			},
			is4k: true,
			want: db.MediaStatusProcessing,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := rollUpShowStatus(tt.seasons, tt.is4k); got != tt.want {
				t.Errorf("rollUpShowStatus(%+v, %v) = %v, want %v", tt.seasons, tt.is4k, got, tt.want)
			}
		})
	}
}
