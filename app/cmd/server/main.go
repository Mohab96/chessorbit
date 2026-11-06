package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"chessorbit/internal/analysis"
	"chessorbit/internal/api"
	"chessorbit/internal/config"
	"chessorbit/internal/email"
	"chessorbit/internal/engine"
	"chessorbit/internal/monitor"
	"chessorbit/internal/store"
)

func main() {
	cfg := config.Load()
	analysis.ApplyTunables(cfg.CriticalCPThreshold, cfg.TimePressureSeconds)

	ctx := context.Background()
	st, err := store.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer st.Close()

	if n, err := st.PromoteAdminsByEmail(ctx, cfg.AdminEmails); err != nil {
		log.Printf("admin bootstrap: %v", err)
	} else if n > 0 {
		log.Printf("admin bootstrap: promoted %d account(s)", n)
	}
	mailer := email.New(cfg)
	stats := monitor.NewStats()
	monCtx, stopMonitor := context.WithCancel(context.Background())
	defer stopMonitor()
	collector := &monitor.Collector{Store: st, Cfg: cfg, Mailer: mailer, Stats: stats}
	go collector.Run(monCtx)

	// Interactive evaluation pool for the board explorer. Optional: without a
	// Stockfish binary the endpoint reports "engine unavailable" and the web
	// app simply hides live evaluation.
	var evalPool *engine.Pool
	if engine.Available(cfg.StockfishPath) {
		evalPool, err = engine.NewPool(cfg.StockfishPath, cfg.StockfishEvalPoolSize, cfg.StockfishEvalDepth)
		if err != nil {
			log.Printf("interactive engine pool unavailable: %v", err)
			evalPool = nil
		} else {
			defer evalPool.Close()
			log.Printf("interactive engine pool ready (%d × depth %d)",
				cfg.StockfishEvalPoolSize, cfg.StockfishEvalDepth)
		}
	} else {
		log.Printf("stockfish not found at %q — interactive evaluation disabled", cfg.StockfishPath)
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           api.NewRouter(cfg, st, evalPool, mailer, stats),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("%s API listening on :%s (env=%s)", cfg.BrandName, cfg.Port, cfg.Env)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	log.Println("server stopped")
}
