// Command wardrobe is the app: pages, API, database and photos.
//
//	wardrobe          serve
//	wardrobe health   exit 0 when the running app answers (Docker's check)
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/eiyanproject/wardrobe/internal/config"
	"github.com/eiyanproject/wardrobe/internal/httpapi"
	"github.com/eiyanproject/wardrobe/internal/obs"
	"github.com/eiyanproject/wardrobe/internal/photo"
	"github.com/eiyanproject/wardrobe/internal/store"
	"github.com/eiyanproject/wardrobe/internal/tagqueue"
	"github.com/eiyanproject/wardrobe/internal/web"
)

// Set by the build: -ldflags "-X main.version=... -X main.commit=..."
var version, commit = "dev", "unknown"

func main() {
	log := obs.NewLogger(os.Stdout)
	cfg, err := config.Load(os.Getenv)
	if err == nil {
		if len(os.Args) > 1 && os.Args[1] == "health" {
			err = health(cfg.Addr)
		} else {
			err = serve(cfg, log)
		}
	}
	if err != nil {
		log.Error("stopped", "err", err.Error())
		os.Exit(1)
	}
}

func health(addr string) error {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	c := http.Client{Timeout: 3 * time.Second}
	res, err := c.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz answered %d", res.StatusCode)
	}
	return nil
}

func serve(cfg config.Config, log *slog.Logger) error {
	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		return err
	}
	st, err := store.Open(filepath.Join(cfg.DataDir, "wardrobe.db"))
	if err != nil {
		return err
	}
	defer st.Close()

	metrics := obs.NewMetrics(version, commit)
	rec, err := obs.NewRecorder(st, cfg.SentryDSN, version, metrics, log)
	if err != nil { // a wrong DSN must not keep the wardrobe shut
		log.Error("errors stay local", "err", err.Error())
		if rec, err = obs.NewRecorder(st, "", version, metrics, log); err != nil {
			return err
		}
	}
	defer rec.Flush(3 * time.Second)

	deps := httpapi.Deps{
		Store: st, Files: photo.Files{Dir: filepath.Join(cfg.DataDir, "photos"), Free: photo.DiskUsed}, Cfg: cfg, Metrics: metrics, Errors: rec, Log: log,
		Now: time.Now, Version: version, Web: web.FS(),
	}
	if cfg.TaggerURL != "" {
		deps.Tags = tagqueue.New(st, deps.Files, tagqueue.Client{URL: cfg.TaggerURL}, rec, metrics, log)
	}
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           httpapi.New(deps),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go deps.CleanDaily(ctx)
	if deps.Tags != nil {
		go deps.Tags.Run(ctx)
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	log.Info("started", "addr", cfg.Addr, "version", version, "glitchtip", cfg.SentryDSN != "")

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	log.Info("stopping")
	bye, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(bye); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
