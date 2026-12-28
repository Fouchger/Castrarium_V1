package httpapi

import (
	"context"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/cardigann"
)

func TestBulkAddJobLifecycle(t *testing.T) {
	job := &bulkAddJob{total: 2}
	if s := job.snapshot(); s.Total != 2 || s.Done != 0 || s.Finished || len(s.Results) != 0 {
		t.Fatalf("fresh job snapshot = %+v", s)
	}
	job.report(bulkAddResult{CatalogID: "a", Name: "A", Added: true})
	job.report(bulkAddResult{CatalogID: "b", Name: "B", Error: "nope"})
	job.finish()
	s := job.snapshot()
	if !s.Finished || s.Done != 2 || len(s.Results) != 2 {
		t.Fatalf("finished job snapshot = %+v", s)
	}
	if s.Results[0].Added != true || s.Results[1].Error != "nope" {
		t.Fatalf("results out of order or wrong: %+v", s.Results)
	}
}

func TestSweepBulkAddJobsRemovesOnlyExpiredFinished(t *testing.T) {
	bulkAddJobsMu.Lock()
	bulkAddJobs = map[string]*bulkAddJob{}
	bulkAddJobsMu.Unlock()

	unfinished := &bulkAddJob{total: 1}
	finishedExpired := &bulkAddJob{finished: true, expires: time.Now().Add(-time.Minute)}
	finishedFresh := &bulkAddJob{finished: true, expires: time.Now().Add(time.Hour)}

	bulkAddJobsMu.Lock()
	bulkAddJobs["unfinished"] = unfinished
	bulkAddJobs["expired"] = finishedExpired
	bulkAddJobs["fresh"] = finishedFresh
	bulkAddJobsMu.Unlock()

	sweepBulkAddJobs()

	bulkAddJobsMu.Lock()
	defer bulkAddJobsMu.Unlock()
	if _, ok := bulkAddJobs["unfinished"]; !ok {
		t.Error("sweep removed an unfinished job")
	}
	if _, ok := bulkAddJobs["expired"]; ok {
		t.Error("sweep kept an expired, finished job")
	}
	if _, ok := bulkAddJobs["fresh"]; !ok {
		t.Error("sweep removed a finished job before its TTL")
	}
}

func TestTestAndAddPublicIndexerUnknownCatalogID(t *testing.T) {
	entry := cardigann.CatalogEntry{ID: "no-such-indexer", Name: "No Such Indexer"}
	// toIndexer fails on the unknown catalog id before ever touching the
	// database, so a nil pool is safe here.
	res := testAndAddPublicIndexer(context.Background(), nil, entry)
	if res.Added {
		t.Fatal("an unknown catalog id should never be added")
	}
	if res.Error == "" {
		t.Fatal("expected an error for an unknown catalog id")
	}
	if res.CatalogID != entry.ID || res.Name != entry.Name {
		t.Fatalf("result identity mismatch: %+v", res)
	}
}
