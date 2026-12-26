// Command grabber is Castrarium's autobrr+cross-seed+qbit_manage module
// (#386): a Torznab-server endpoint wrapping every indexer the main app
// already knows about (#388), an IRC instant-grab engine (#391), a
// cross-seed engine (#389), and a qbit_manage-style share-limit/cleanup
// engine (#390) — all auto-wired off the same indexers a user configures
// once in Settings > Indexers, with no separate per-tool setup.
//
// It is a second entrypoint from the same Go module as cmd/server, not a
// separate service/repo: see docker-compose.yml's grabber service and
// Dockerfile's grabber build target. It connects to the same Postgres and
// Redis cmd/server does rather than a second database/cache layer (see
// issue #386's own scope note), but deliberately does NOT run
// db.Migrate itself — cmd/server owns schema migrations exclusively, so
// two processes never race applying the same migration on a cold start.
// Until cmd/server has migrated, grabber's own queries simply fail and its
// health check stays unready; there's nothing for it to do yet regardless.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Fouchger/Castrarium/internal/config"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/grabber"
	"github.com/Fouchger/Castrarium/internal/jobqueue"
)

func main() {
	cfg := config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.PostgresDSN())
	if err != nil {
		log.Fatalf("grabber: database connection failed: %v", err)
	}
	defer pool.Close()

	queue := jobqueue.New(cfg.RedisAddr)
	defer queue.Close()

	app := grabber.New(pool, queue)
	app.RegisterJobs()

	go func() {
		if err := queue.Start(ctx); err != nil && ctx.Err() == nil {
			log.Printf("grabber: job queue stopped: %v", err)
		}
	}()

	go app.StartCrossSeedScan(ctx)
	go app.StartShareLimitScan(ctx)
	go app.StartIRCEngine(ctx)

	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: app.Router(),
	}

	go func() {
		log.Printf("grabber: listening on %s", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("grabber: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
