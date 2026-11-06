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
	fmt.Fprintf(&b, "# HELP chessorbit_up Whether the API process is serving.\n# TYPE chessorbit_up gauge\nchessorbit_up 1\n")
	fmt.Fprintf(&b, "# HELP chessorbit_db_up Whether the database responds.\n# TYPE chessorbit_db_up gauge\nchessorbit_db_up %d\n", dbUp)
	fmt.Fprintf(&b, "# HELP chessorbit_users_total Registered non-system accounts.\n# TYPE chessorbit_users_total gauge\nchessorbit_users_total %d\n", counts.UsersTotal)
	fmt.Fprintf(&b, "chessorbit_users_active_24h %d\n", counts.ActiveUsers24h)
	fmt.Fprintf(&b, "# HELP chessorbit_games_total Imported games.\n# TYPE chessorbit_games_total gauge\nchessorbit_games_total %d\n", counts.GamesTotal)
	fmt.Fprintf(&b, "chessorbit_puzzles_total %d\n", counts.PuzzlesTotal)
	b.WriteString("# HELP chessorbit_queue_jobs Jobs by queue status.\n# TYPE chessorbit_queue_jobs gauge\n")
	fmt.Fprintf(&b, "chessorbit_queue_jobs{status=\"pending\"} %d\n", counts.QueuePending)
	fmt.Fprintf(&b, "chessorbit_queue_jobs{status=\"running\"} %d\n", counts.QueueRunning)
	fmt.Fprintf(&b, "chessorbit_queue_jobs{status=\"failed\"} %d\n", counts.QueueFailed)
	fmt.Fprintf(&b, "# HELP chessorbit_queue_oldest_seconds Age of the oldest pending job.\n# TYPE chessorbit_queue_oldest_seconds gauge\nchessorbit_queue_oldest_seconds %d\n", counts.OldestPendingSecs)
	fmt.Fprintf(&b, "# HELP chessorbit_worker_last_seen_timestamp_seconds Last worker heartbeat.\n# TYPE chessorbit_worker_last_seen_timestamp_seconds gauge\nchessorbit_worker_last_seen_timestamp_seconds %d\n", workerSeen)
	fmt.Fprintf(&b, "chessorbit_worker_jobs_done_total %d\nchessorbit_worker_jobs_failed_total %d\n", done, failed)
	fmt.Fprintf(&b, "chessorbit_llm_tokens_24h %d\n", counts.LLMTokens24h)
	fmt.Fprintf(&b, "chessorbit_db_bytes %d\n", counts.DBBytes)
	fmt.Fprintf(&b, "# HELP chessorbit_build_info Build identifier.\n# TYPE chessorbit_build_info gauge\nchessorbit_build_info{version=\"dev\"} 1\n")
	_, _ = w.Write([]byte(b.String()))
}
