// Package jobs implements the Postgres-backed worker loop. Jobs are claimed
// with FOR UPDATE SKIP LOCKED, so any number of workers can run safely.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"postmortem/internal/analysis"
	"postmortem/internal/email"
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
	Mailer      email.Sender
	AdminEmails []string
	BrandName   string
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
	w.alertExistingQuotaFailure(ctx)
	if w.Concurrency < 1 {
		w.Concurrency = 2
	}
	go w.requeueLoop(ctx)
	go w.scheduleLoop(ctx)
	go w.heartbeatLoop(ctx)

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

func (w *Worker) alertExistingQuotaFailure(ctx context.Context) {
	job, err := w.Store.LatestQuotaBlockedJob(ctx)
	if err != nil {
		log.Printf("jobs: inspect existing quota failures: %v", err)
		return
	}
	if job == nil || job.Error == nil {
		return
	}
	log.Printf("jobs: found existing Gemini quota failure in job #%d; creating an admin incident", job.ID)
	if err := w.Store.RecordJobEvent(ctx, job.ID, job.Type, "failed", *job.Error, job.Attempts); err != nil {
		log.Printf("jobs: record existing quota failure #%d: %v", job.ID, err)
	}
	w.alertJobFailure(ctx, &model.Job{
		ID: job.ID, Type: job.Type, Attempts: job.Attempts,
		MaxAttempts: job.MaxAttempts,
	}, errors.New(*job.Error))
}

func (w *Worker) handle(ctx context.Context, j *model.Job) {
	log.Printf("jobs: %s #%d start (attempt %d/%d)", j.Type, j.ID, j.Attempts, j.MaxAttempts)
	w.recordJobEvent(ctx, j, "started", "Job started")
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
		w.recordJobEvent(ctx, j, "failed", err.Error())
		w.alertJobFailure(ctx, j, err)
		if ferr := w.Store.FailJob(ctx, j.ID, err.Error()); ferr != nil {
			log.Printf("jobs: record failure: %v", ferr)
		}
		return
	}
	if err := w.Store.CompleteJob(ctx, j.ID); err != nil {
		log.Printf("jobs: complete %d: %v", j.ID, err)
		return
	}
	w.recordJobEvent(ctx, j, "completed", "Job completed successfully")
}

func (w *Worker) recordJobEvent(ctx context.Context, job *model.Job, event, message string) {
	if err := w.Store.RecordJobEvent(ctx, job.ID, job.Type, event, message, job.Attempts); err != nil {
		log.Printf("jobs: record event for #%d: %v", job.ID, err)
	}
}

func (w *Worker) alertJobFailure(ctx context.Context, job *model.Job, failure error) {
	message := failure.Error()
	critical := strings.Contains(message, "429") || strings.Contains(strings.ToLower(message), "quota") || job.Attempts >= job.MaxAttempts
	severity := "warning"
	if critical {
		severity = "critical"
	}
	kind := "job_failure_warning_" + job.Type
	if critical {
		kind = "job_failure_critical_" + job.Type
	}
	if exists, err := w.Store.RecentAlertExists(ctx, kind, time.Now().Add(-30*time.Minute)); err == nil && exists {
		return
	}
	alertAge, err := w.Store.LatestAlertAge(ctx, kind)
	if err != nil {
		log.Printf("jobs: alert cooldown %s: %v", kind, err)
	}
	shortMessage := message
	if len(shortMessage) > 3000 {
		shortMessage = shortMessage[:3000]
	}
	alertMessage := fmt.Sprintf("%s job #%d failed on attempt %d/%d: %s", job.Type, job.ID, job.Attempts, job.MaxAttempts, shortMessage)
	details := map[string]any{"job_id": job.ID, "job_type": job.Type, "attempts": job.Attempts, "max_attempts": job.MaxAttempts, "error": shortMessage}
	alertID, err := w.Store.AddAdminAlert(ctx, kind, severity, alertMessage, details)
	if err != nil {
		log.Printf("jobs: create failure alert #%d: %v", job.ID, err)
		return
	}
	if !critical || alertAge < 6*time.Hour {
		return
	}
	sent := false
	for _, to := range w.AdminEmails {
		providerID := ""
		status, errText := "failed", "email sender is not configured"
		if w.Mailer != nil {
			var sendErr error
			providerID, sendErr = w.Mailer.Send(ctx, email.Alert(to,
				"CRITICAL: "+w.BrandName+" job failure", alertMessage, w.BrandName))
			if sendErr == nil {
				status, errText = "sent", ""
				sent = true
			} else {
				errText = sendErr.Error()
			}
		}
		if err := w.Store.LogEmail(ctx, nil, to, "critical_job_failure", "worker", providerID, status, errText); err != nil {
			log.Printf("jobs: log alert email: %v", err)
		}
	}
	if sent {
		_ = w.Store.MarkAlertNotified(ctx, alertID)
	} else if len(w.AdminEmails) == 0 {
		log.Printf("jobs: critical failure alert (no ADMIN_EMAILS configured): %s", alertMessage)
	}
}

func (w *Worker) handleIngest(ctx context.Context, j *model.Job, source string) error {
	var p struct {
		UserID string `json:"user_id"`
		Older  bool   `json:"older"`
		Limit  int    `json:"limit"`
	}
	if err := json.Unmarshal(j.Payload, &p); err != nil {
		return err
	}
	if p.UserID == "" {
		return errors.New("ingest job without user_id")
	}
	user, err := w.Store.GetUserByID(ctx, p.UserID)
	if err != nil {
		return err
	}
	if user == nil || !user.EmailVerified {
		log.Printf("jobs: skipping %s import for unverified user %s", source, p.UserID)
		return nil
	}
	var res *ingest.Result
	switch source {
	case "lichess":
		if p.Older {
			res, err = w.Ingest.IngestLichessOlder(ctx, p.UserID, p.Limit)
		} else {
			res, err = w.Ingest.IngestLichess(ctx, p.UserID, false)
		}
	case "chess_com":
		if p.Older {
			res, err = w.Ingest.IngestChessComOlder(ctx, p.UserID, p.Limit)
		} else {
			res, err = w.Ingest.IngestChessCom(ctx, p.UserID)
		}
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
		GameID        string `json:"game_id"`
		SkipNarrative bool   `json:"skip_narrative"`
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
	// Load tests skip it so they measure the analysis pipeline, not the LLM.
	if !p.SkipNarrative {
		if err := w.Store.EnqueueJob(ctx, "narrative_game",
			map[string]string{"game_id": p.GameID}, time.Now()); err != nil {
			log.Printf("jobs: enqueue narrative: %v", err)
		}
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
	if settings, err := w.Store.LoadSettings(ctx, model.DefaultSettings()); err == nil && !settings.LLMEnabled {
		log.Printf("jobs: skipping narrative for game %s (LLM disabled by admin)", p.GameID)
		return nil
	}
	g, err := w.Store.GetGameAnyUser(ctx, p.GameID)
	if err != nil {
		return err
	}
	if g == nil {
		return fmt.Errorf("game %s not found", p.GameID)
	}
	user, err := w.Store.GetUserByID(ctx, g.UserID)
	if err != nil {
		return err
	}
	if user == nil || !user.EmailVerified {
		log.Printf("jobs: skipping narrative for game %s (account email is unverified)", p.GameID)
		return nil
	}
	evals, err := w.Store.GetMoveEvals(ctx, p.GameID)
	if err != nil {
		return err
	}
	moments, err := w.Store.GetMoments(ctx, p.GameID)
	if err != nil {
		return err
	}
	if !w.Narrator.Available() {
		// Not an error per se — evals and moments work without an LLM, and
		// the API serves the deterministic story for every moment.
		log.Printf("jobs: skipping narrative for game %s (no LLM provider configured)", p.GameID)
		return nil
	}
	summary := narrative.BuildSummary(g, evals, moments)
	facts := narrative.FactsForGame(evals, moments, summary)

	// ---- the 3-paragraph debrief: grounded, or not stored at all ----
	keepNarrative := false
	var text string
	var usage narrative.Usage
	w.paceNarrative()
	text, usage, err = w.Narrator.Generate(ctx, summary)
	if err != nil {
		return err
	}
	if violations := narrative.Verify(text, facts); len(violations) > 0 {
		log.Printf("narrative: game %s draft had %d unsupported fact(s); repairing", p.GameID, len(violations))
		w.paceNarrative()
		retry, retryUsage, rerr := w.Narrator.Generate(ctx,
			narrative.RepairPromptNarrative(summary, text, violations))
		if rerr != nil {
			return rerr
		}
		if again := narrative.Verify(retry, facts); len(again) > 0 {
			// Verification is the trust boundary: an unsupported story is
			// worse than no story. The review keeps its "no narrative yet"
			// state and the user can regenerate.
			log.Printf("narrative: game %s failed its fact check twice (%v); dropping", p.GameID, again)
		} else {
			text, keepNarrative = retry, true
			usage.InputTokens += retryUsage.InputTokens
			usage.OutputTokens += retryUsage.OutputTokens
		}
	} else {
		keepNarrative = true
	}

	// ---- per-moment commentary: one batched call, verified per moment ----
	if len(moments) > 0 {
		stories := make(map[int]string, len(moments))
		for _, m := range moments {
			stories[m.Ply] = analysis.MomentCommentary(g, evals, m)
		}
		prompt := narrative.BuildCommentaryPrompt(summary, moments, stories)
		w.paceNarrative()
		generated, raw, cu, cerr := w.Narrator.GenerateCommentary(ctx, prompt)
		if cerr != nil {
			log.Printf("commentary: game %s: %v (deterministic stories remain)", p.GameID, cerr)
		} else {
			approved := map[int]string{}
			var bad []string
			for ply, txt := range generated {
				if violations := narrative.Verify(txt, facts); len(violations) == 0 {
					approved[ply] = txt
				} else {
					for _, v := range violations {
						bad = append(bad, fmt.Sprintf("ply %d: %s", ply, v))
					}
				}
			}
			if len(bad) > 0 {
				log.Printf("commentary: game %s had %d unsupported fact(s); repairing", p.GameID, len(bad))
				w.paceNarrative()
				if retried, _, ru, rerr := w.Narrator.GenerateCommentary(ctx,
					narrative.RepairPromptCommentary(prompt, raw, bad)); rerr == nil {
					cu.InputTokens += ru.InputTokens
					cu.OutputTokens += ru.OutputTokens
					for ply, txt := range retried {
						if _, ok := approved[ply]; !ok && len(narrative.Verify(txt, facts)) == 0 {
							approved[ply] = txt
						}
					}
				} else {
					log.Printf("commentary: repair call for game %s failed: %v", p.GameID, rerr)
				}
			}
			if err := w.Store.UpdateMomentCommentaries(ctx, p.GameID, approved); err != nil {
				log.Printf("commentary: store for game %s: %v", p.GameID, err)
			}
			// The commentary call belongs to this narrative job's budget.
			usage.InputTokens += cu.InputTokens
			usage.OutputTokens += cu.OutputTokens
		}
	}

	if !keepNarrative {
		// Commentary may still have been stored above; the debrief itself
		// stays absent until a regeneration produces grounded text.
		return nil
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

// heartbeatLoop reports worker liveness and cumulative job counts to the
// monitoring collector.
func (w *Worker) heartbeatLoop(ctx context.Context) {
	report := func() {
		done, failed, err := w.Store.JobCounts(ctx)
		if err != nil {
			return
		}
		if err := w.Store.RecordHeartbeat(ctx, "worker", done, failed); err != nil {
			log.Printf("jobs: heartbeat: %v", err)
		}
	}
	report()
	t := time.NewTicker(20 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			report()
		}
	}
}
