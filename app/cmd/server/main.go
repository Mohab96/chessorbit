package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"postmortem/internal/analysis"
	"postmortem/internal/api"
	"postmortem/internal/config"
	"postmortem/internal/store"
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

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           api.NewRouter(cfg, st),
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
