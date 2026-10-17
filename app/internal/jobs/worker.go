// Package jobs implements the Postgres-backed worker loop. Jobs are claimed
// with FOR UPDATE SKIP LOCKED, so any number of workers can run safely.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"postmortem/internal/analysis"
	"postmortem/internal/engine"
	"postmortem/internal/ingest"
	"postmortem/internal/model"
	"postmortem/internal/narrative"
	"postmortem/internal/store"
)

type Worker struct {
	Store       *store.Store
	Pool        *engine.Pool // nil when stockfish is unavailable
	Ingest      *ingest.Service
	Narrator    *narrative.Client
	MaxPlies    int // analysis truncation (0 = full game)
	Concurrency int

	// NarrativeMinInterval paces narrative job starts so bulk backfills (and
	// retries) stay under provider rate limits (free tiers 429 quickly).
	NarrativeMinInterval time.Duration

	narrativeMu   sync.Mutex
	lastNarrative time.Time
}

// Run starts the main loop plus the stale-job requeuer and the sync scheduler.
// Blocks until ctx is cancelled.
func (w *Worker) Run(ctx context.Context) {
	if w.Concurrency < 1 {
		w.Concurrency = 2
	}
	go w.requeueLoop(ctx)
	go w.scheduleLoop(ctx)

	sem := make(chan struct{}, w.Concurrency)
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		sem <- struct{}{} // block when at capacity
		job, err := w.Store.ClaimJob(ctx)
		if err != nil {
			<-sem
			if ctx.Err() != nil {
				return
			}
			log.Printf("jobs: claim error: %v", err)
			time.Sleep(2 * time.Second)
			continue
		}
		if job == nil {
			<-sem
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
			continue
		}
		go func(j *model.Job) {
			defer func() { <-sem }()
			w.handle(ctx, j)
		}(job)
	}
}

func (w *Worker) handle(ctx context.Context, j *model.Job) {
	log.Printf("jobs: %s #%d start (attempt %d/%d)", j.Type, j.ID, j.Attempts, j.MaxAttempts)
	var err error
	switch j.Type {
	case "ingest_lichess":
		err = w.handleIngest(ctx, j, "lichess")
	case "ingest_chesscom":
		err = w.handleIngest(ctx, j, "chess_com")
	case "analyze_game":
		err = w.handleAnalyze(ctx, j)
	case "narrative_game":
		err = w.handleNarrative(ctx, j)
	default:
		err = fmt.Errorf("unknown job type %q", j.Type)
	}
	if err != nil {
		log.Printf("jobs: %s #%d failed: %v", j.Type, j.ID, err)
		if ferr := w.Store.FailJob(ctx, j.ID, err.Error()); ferr != nil {
			log.Printf("jobs: record failure: %v", ferr)
		}
		return
	}
	if err := w.Store.CompleteJob(ctx, j.ID); err != nil {
		log.Printf("jobs: complete %d: %v", j.ID, err)
	}
}

func (w *Worker) handleIngest(ctx context.Context, j *model.Job, source string) error {
	var p struct {
		UserID string `json:"user_id"`
		Older  bool   `json:"older"`
	}
	if err := json.Unmarshal(j.Payload, &p); err != nil {
		return err
	}
	if p.UserID == "" {
		return errors.New("ingest job without user_id")
	}
	var (
		res *ingest.Result
		err error
	)
	switch source {
	case "lichess":
		res, err = w.Ingest.IngestLichess(ctx, p.UserID, p.Older)
	case "chess_com":
		res, err = w.Ingest.IngestChessCom(ctx, p.UserID)
	}
	if err != nil {
		return err
	}
	log.Printf("jobs: ingest %s user=%s fetched=%d inserted=%d skipped=%d",
		source, p.UserID, res.Fetched, res.Inserted, res.Skipped)
	return nil
}

func (w *Worker) handleAnalyze(ctx context.Context, j *model.Job) error {
	var p struct {
		GameID string `json:"game_id"`
	}
	if err := json.Unmarshal(j.Payload, &p); err != nil {
		return err
	}
	if p.GameID == "" {
		return errors.New("analyze job without game_id")
	}
	g, err := w.Store.GetGameAnyUser(ctx, p.GameID)
	if err != nil {
		return err
	}
	if g == nil {
		return fmt.Errorf("game %s not found", p.GameID)
	}
	if w.Pool == nil {
		msg := "stockfish is not installed on the server"
		_ = w.Store.SetGameStatus(ctx, p.GameID, "failed", &msg)
		return errors.New("stockfish unavailable")
	}

	color := "white"
	if g.PlayerColor != nil {
		color = *g.PlayerColor
	}
	if err := w.Store.SetGameStatus(ctx, p.GameID, "running", nil); err != nil {
		return err
	}

	eng, err := w.Pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer w.Pool.Release(eng)

	// Idempotency: clear any partial rows from a previous attempt.
	if err := w.Store.DeleteDerivedData(ctx, p.GameID); err != nil {
		return err
	}

	res, err := analysis.Analyze(ctx, eng, g.PGN, color, analysis.Options{MaxPlies: w.MaxPlies})
	if err != nil {
		msg := err.Error()
		_ = w.Store.SetGameStatus(ctx, p.GameID, "failed", &msg)
		return err
	}
	if err := w.Store.InsertMoveEvals(ctx, p.GameID, res.Evals); err != nil {
		return err
	}
	if err := w.Store.InsertMoments(ctx, p.GameID, res.Moments); err != nil {
		return err
	}
	numMoves := res.NumMoves
	if err := w.Store.FinishAnalysis(ctx, p.GameID, store.AnalysisColumns{
		Accuracy:      res.Accuracy,
		AccOpening:    res.AccOpening,
		AccMiddlegame: res.AccMiddlegame,
		AccEndgame:    res.AccEndgame,
		BishopPair:    res.BishopPairUser,
		OCB:           res.OCB,
		NumMoves:      &numMoves,
	}); err != nil {
		return err
	}
	log.Printf("jobs: analyzed game %s: %d plies, %d moments", p.GameID, len(res.Evals), len(res.Moments))

	// Narrative is best-effort; failures there never fail the analysis.
	if err := w.Store.EnqueueJob(ctx, "narrative_game",
		map[string]string{"game_id": p.GameID}, time.Now()); err != nil {
		log.Printf("jobs: enqueue narrative: %v", err)
	}
	return nil
}

func (w *Worker) handleNarrative(ctx context.Context, j *model.Job) error {
	var p struct {
		GameID string `json:"game_id"`
	}
	if err := json.Unmarshal(j.Payload, &p); err != nil {
		return err
	}
	if p.GameID == "" {
		return errors.New("narrative job without game_id")
	}
	if !w.Narrator.Available() {
		// Not an error per se — evals and moments work without an LLM. The
		// game simply has no narrative until a provider key is configured.
		log.Printf("jobs: skipping narrative for game %s (no LLM provider configured)", p.GameID)
		return nil
	}
	g, err := w.Store.GetGameAnyUser(ctx, p.GameID)
	if err != nil {
		return err
	}
	if g == nil {
		return fmt.Errorf("game %s not found", p.GameID)
	}
	evals, err := w.Store.GetMoveEvals(ctx, p.GameID)
	if err != nil {
		return err
	}
	moments, err := w.Store.GetMoments(ctx, p.GameID)
	if err != nil {
		return err
	}
	summary := narrative.BuildSummary(g, evals, moments)
	w.paceNarrative()
	text, usage, err := w.Narrator.Generate(ctx, summary)
	if err != nil {
		return err
	}
	modelName := w.Narrator.Model
	inTok, outTok := usage.InputTokens, usage.OutputTokens
	n := &model.Narrative{
		Narrative:     text,
		Model:         &modelName,
		PromptVersion: narrative.PromptVersion,
		InputTokens:   &inTok,
		OutputTokens:  &outTok,
	}
	return w.Store.UpsertNarrative(ctx, p.GameID, n)
}

// paceNarrative spaces consecutive narrative job starts by at least
// NarrativeMinInterval. The sleep happens under the mutex, so starts queue up
// single-file while in-flight calls still overlap.
func (w *Worker) paceNarrative() {
	if w.NarrativeMinInterval <= 0 {
		return
	}
	w.narrativeMu.Lock()
	defer w.narrativeMu.Unlock()
	if wait := time.Until(w.lastNarrative.Add(w.NarrativeMinInterval)); wait > 0 {
		time.Sleep(wait)
	}
	w.lastNarrative = time.Now()
}

func (w *Worker) requeueLoop(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			n, err := w.Store.RequeueStale(ctx, 10*time.Minute)
			if err != nil {
				log.Printf("jobs: requeue stale: %v", err)
				continue
			}
			if n > 0 {
				log.Printf("jobs: requeued %d stale job(s)", n)
			}
		}
	}
}

// scheduleLoop enqueues ingest jobs for users that connect an account or have
// not synced in 24h. Runs at startup and every 6 hours.
func (w *Worker) scheduleLoop(ctx context.Context) {
	w.scheduleSyncs(ctx)
	t := time.NewTicker(6 * time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.scheduleSyncs(ctx)
		}
	}
}

func (w *Worker) scheduleSyncs(ctx context.Context) {
	users, err := w.Store.UsersDueForSync(ctx)
	if err != nil {
		log.Printf("jobs: scheduler: %v", err)
		return
	}
	for _, u := range users {
		if u.LichessUsername != nil && *u.LichessUsername != "" {
			_ = w.Store.EnqueueJob(ctx, "ingest_lichess", map[string]string{"user_id": u.ID}, time.Now())
		}
		if u.ChessComUsername != nil && *u.ChessComUsername != "" {
			_ = w.Store.EnqueueJob(ctx, "ingest_chesscom", map[string]string{"user_id": u.ID}, time.Now())
		}
	}
	if len(users) > 0 {
		log.Printf("jobs: scheduler queued syncs for %d user(s)", len(users))
	}
}
