package api

import (
	"fmt"
	"net/http"
	"strings"
)

// prometheusMetrics exposes a small, dependency-free scrape endpoint for an
// external uptime monitor. It is public by default; set METRICS_TOKEN to
// require a bearer token.
func (h *Handler) prometheusMetrics(w http.ResponseWriter, r *http.Request) {
	if h.Cfg.MetricsToken != "" {
		auth := r.Header.Get("Authorization")
		if auth != "Bearer "+h.Cfg.MetricsToken && r.URL.Query().Get("token") != h.Cfg.MetricsToken {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
	}
	counts, err := h.Store.SystemCounts(r.Context())
	if err != nil {
		http.Error(w, "metrics unavailable", http.StatusInternalServerError)
		return
	}
	dbUp := 1
	if err := h.Store.Ping(r.Context()); err != nil {
		dbUp = 0
	}
	worker, _ := h.Store.WorkerHeartbeat(r.Context(), "worker")
	workerSeen := int64(0)
	done, failed := int64(0), int64(0)
	if worker != nil {
		workerSeen = worker.LastSeenAt.Unix()
		done, failed = worker.JobsDone, worker.JobsFailed
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	var b strings.Builder
	fmt.Fprintf(&b, "# HELP postmortem_up Whether the API process is serving.\n# TYPE postmortem_up gauge\npostmortem_up 1\n")
	fmt.Fprintf(&b, "# HELP postmortem_db_up Whether the database responds.\n# TYPE postmortem_db_up gauge\npostmortem_db_up %d\n", dbUp)
	fmt.Fprintf(&b, "# HELP postmortem_users_total Registered non-system accounts.\n# TYPE postmortem_users_total gauge\npostmortem_users_total %d\n", counts.UsersTotal)
	fmt.Fprintf(&b, "postmortem_users_active_24h %d\n", counts.ActiveUsers24h)
	fmt.Fprintf(&b, "# HELP postmortem_games_total Imported games.\n# TYPE postmortem_games_total gauge\npostmortem_games_total %d\n", counts.GamesTotal)
	fmt.Fprintf(&b, "postmortem_puzzles_total %d\n", counts.PuzzlesTotal)
	b.WriteString("# HELP postmortem_queue_jobs Jobs by queue status.\n# TYPE postmortem_queue_jobs gauge\n")
	fmt.Fprintf(&b, "postmortem_queue_jobs{status=\"pending\"} %d\n", counts.QueuePending)
	fmt.Fprintf(&b, "postmortem_queue_jobs{status=\"running\"} %d\n", counts.QueueRunning)
	fmt.Fprintf(&b, "postmortem_queue_jobs{status=\"failed\"} %d\n", counts.QueueFailed)
	fmt.Fprintf(&b, "# HELP postmortem_queue_oldest_seconds Age of the oldest pending job.\n# TYPE postmortem_queue_oldest_seconds gauge\npostmortem_queue_oldest_seconds %d\n", counts.OldestPendingSecs)
	fmt.Fprintf(&b, "# HELP postmortem_worker_last_seen_timestamp_seconds Last worker heartbeat.\n# TYPE postmortem_worker_last_seen_timestamp_seconds gauge\npostmortem_worker_last_seen_timestamp_seconds %d\n", workerSeen)
	fmt.Fprintf(&b, "postmortem_worker_jobs_done_total %d\npostmortem_worker_jobs_failed_total %d\n", done, failed)
	fmt.Fprintf(&b, "postmortem_llm_tokens_24h %d\n", counts.LLMTokens24h)
	fmt.Fprintf(&b, "postmortem_db_bytes %d\n", counts.DBBytes)
	fmt.Fprintf(&b, "# HELP postmortem_build_info Build identifier.\n# TYPE postmortem_build_info gauge\npostmortem_build_info{version=\"dev\"} 1\n")
	_, _ = w.Write([]byte(b.String()))
}
