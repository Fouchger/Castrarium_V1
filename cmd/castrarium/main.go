// Command castrarium is Castrarium's entry point: a single binary covering every domain.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Fouchger/Castrarium/internal/app"
	"github.com/Fouchger/Castrarium/internal/server"
)

// version is overridden at build time via -ldflags "-X main.version=...", set from the real git
// tag/sha by deploy/docker/Dockerfile's CASTRARIUM_VERSION build arg (itself derived in
// .github/workflows/ci.yml the same way the image's own tags are) -- #125's About settings tab.
// "dev" (unset) is correct for a plain `go build`/`go run` from a checkout.
var version = "dev"

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	a, err := app.New(ctx, logger, version)
	if err != nil {
		logger.Error("startup failed", "error", err)
		os.Exit(1)
	}
	defer a.Close()
	// From here on, log through the one app.New actually built (mirrors into the Logs settings
	// tab's ring buffer, #133) -- not the original logger variable above, which never reaches it.
	logger = a.Logger()

	go func() {
		logger.Info("listening", "addr", a.Config.HTTPAddr)
		if err := a.Server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down")

	if err := server.Shutdown(context.Background(), a.Server, 10*time.Second); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
	}
}
