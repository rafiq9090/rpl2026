package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"rpl-live-score/internal/backup"
	"rpl-live-score/internal/config"
	"rpl-live-score/internal/db"
	"rpl-live-score/internal/httpapi"
	"rpl-live-score/internal/realtime"
	"rpl-live-score/internal/store"
)

func main() {
	cfg := config.Load()

	bkp := backup.NewManager(cfg.SupabaseURL, cfg.SupabaseServiceKey, cfg.DBPath)
	if err := bkp.RestoreIfExists(context.Background()); err != nil {
		log.Printf("warning: supabase restore failed: %v", err)
	}

	pools, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer pools.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	bkp.Start(ctx, pools.Writer)

	st := store.New(pools, cfg.SeasonID)
	hub := realtime.NewHub(ctx, cfg.MaxSSEClients, cfg.MaxSSEPerIP)

	// Hydrate live matches & tournament streams on cold boot
	if liveMatches, err := st.HydrateLiveMatches(ctx); err == nil {
		for _, m := range liveMatches {
			_ = hub.PublishMatch(m)
		}
	}
	if ticker, err := st.ListMatchesTicker(ctx, "ALL", "ALL", ""); err == nil {
		_ = hub.PublishTournament("ticker", ticker)
	}
	if standings, err := st.GetStandings(ctx); err == nil {
		_ = hub.PublishTournament("standings", standings)
	}
	if lb, err := st.GetLeaderboards(ctx); err == nil {
		_ = hub.PublishTournament("leaderboards", lb)
	}
	if sponsors, err := st.ListSponsors(ctx, true); err == nil {
		_ = hub.PublishTournament("sponsors", sponsors)
	}

	// Hourly expired session cleanup
	go func() {
		t := time.NewTicker(1 * time.Hour)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				st.PurgeExpiredSessions(ctx)
			}
		}
	}()

	api := httpapi.New(cfg, pools, st, hub, bkp)
	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      0, // MUST be 0 for SSE streams
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Printf("RPL Live Score server listening on http://localhost:%s (env=%s)", cfg.Port, cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("Shutting down cleanly...")
	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
	if err := bkp.AutoBackupIfAllowed(shutCtx); err != nil {
		log.Printf("warning: final supabase backup failed: %v", err)
	}
}
