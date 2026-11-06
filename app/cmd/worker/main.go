package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"chessorbit/internal/analysis"
	"chessorbit/internal/config"
	"chessorbit/internal/email"
	"chessorbit/internal/engine"
	"chessorbit/internal/ingest"
	"chessorbit/internal/jobs"
	"chessorbit/internal/narrative"
	"chessorbit/internal/store"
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
	nar := narrative.NewClient(cfg.LLMProvider, cfg.LLMAPIKey, cfg.LLMModel, cfg.LLMBaseURL)
	if !nar.Available() {
		log.Printf("WARN: no narrative LLM configured — set any of ANTHROPIC_API_KEY, OPENAI_API_KEY, GEMINI_API_KEY, XAI_API_KEY, DEEPSEEK_API_KEY, OPENROUTER_API_KEY, GROQ_API_KEY (or LLM_API_KEY + LLM_BASE_URL + LLM_MODEL); narratives will be skipped")
	} else {
		log.Printf("narratives: provider=%s model=%s", cfg.LLMProvider, cfg.LLMModel)
	}

	w := &jobs.Worker{
		Store:                st,
		Pool:                 pool,
		Ingest:               ing,
		Narrator:             nar,
		Mailer:               email.New(cfg),
		AdminEmails:          cfg.AdminEmails,
		BrandName:            cfg.BrandName,
		MaxPlies:             cfg.AnalysisMaxPlies,
		Concurrency:          cfg.StockfishPoolSize,
		NarrativeMinInterval: cfg.NarrativeMinInterval,
	}
	if w.Concurrency < 1 {
		w.Concurrency = 2
	}
	w.Concurrency++ // keep a slot free for ingest/narrative while analysis saturates the pool

	log.Printf("worker started (concurrency=%d)", w.Concurrency)
	w.Run(ctx)
	log.Println("worker stopped")
}
