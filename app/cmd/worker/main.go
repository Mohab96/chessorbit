package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"postmortem/internal/analysis"
	"postmortem/internal/config"
	"postmortem/internal/engine"
	"postmortem/internal/ingest"
	"postmortem/internal/jobs"
	"postmortem/internal/narrative"
	"postmortem/internal/store"
)

func main() {
	cfg := config.Load()
	analysis.ApplyTunables(cfg.CriticalCPThreshold, cfg.TimePressureSeconds)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	st, err := store.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer st.Close()

	var pool *engine.Pool
	if engine.Available(cfg.StockfishPath) {
		pool, err = engine.NewPool(cfg.StockfishPath, cfg.StockfishPoolSize, cfg.StockfishDepth)
		if err != nil {
			log.Printf("WARN: could not start stockfish pool: %v (analysis jobs will fail)", err)
			pool = nil
		} else {
			log.Printf("stockfish ready: %s depth=%d pool=%d", cfg.StockfishPath, cfg.StockfishDepth, cfg.StockfishPoolSize)
			defer pool.Close()
		}
	} else {
		log.Printf("WARN: stockfish not found at %q; analysis jobs will fail until it is installed", cfg.StockfishPath)
	}

	ing := &ingest.Service{
		Store:    st,
		Lichess:  ingest.NewLichessClient(),
		ChessCom: ingest.NewChessComClient(fmt.Sprintf("%s/1.0 (personal chess analysis)", cfg.BrandName)),
	}
	nar := narrative.NewClient(cfg.AnthropicAPIKey, cfg.AnthropicModel)
	if !nar.Available() {
		log.Printf("WARN: ANTHROPIC_API_KEY not set; narrative jobs will fail (evals and moments still work)")
	}

	w := &jobs.Worker{
		Store:       st,
		Pool:        pool,
		Ingest:      ing,
		Anthropic:   nar,
		MaxPlies:    cfg.AnalysisMaxPlies,
		Concurrency: cfg.StockfishPoolSize,
	}
	if w.Concurrency < 1 {
		w.Concurrency = 2
	}
	w.Concurrency++ // keep a slot free for ingest/narrative while analysis saturates the pool

	log.Printf("worker started (concurrency=%d)", w.Concurrency)
	w.Run(ctx)
	log.Println("worker stopped")
}
