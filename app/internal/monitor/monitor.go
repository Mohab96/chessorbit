// Package monitor collects the time-series and alerts shown in the admin
// monitoring page. It runs inside the API process; worker liveness is reported
// by the worker itself.
package monitor

import (
	"context"
	"fmt"
	"log"
	"runtime"
	"sync"
	"syscall"
	"time"

	"chessorbit/internal/config"
	"chessorbit/internal/email"
	"chessorbit/internal/model"
	"chessorbit/internal/store"
)

// Stats aggregates HTTP requests in memory. Snapshot is called once a minute
// by the collector, which flushes the buckets to Postgres.
type Stats struct {
	mu      sync.Mutex
	buckets map[statKey]*agg
}

type statKey struct {
	bucket      time.Time
	route       string
	method      string
	statusClass string
}

type agg struct {
	count, sumMS, maxMS int
}

func NewStats() *Stats {
	return &Stats{buckets: map[statKey]*agg{}}
}

func (s *Stats) Observe(route, method string, status int, d time.Duration) {
	if route == "" {
		route = "unmatched"
	}
	if method == "" {
		method = "OTHER"
	}
	ms := int(d.Milliseconds())
	if ms < 0 {
		ms = 0
	}
	key := statKey{
		bucket:      time.Now().UTC().Truncate(time.Minute),
		route:       route,
		method:      method,
		statusClass: fmt.Sprintf("%dxx", status/100),
	}
	s.mu.Lock()
	a := s.buckets[key]
	if a == nil {
		a = &agg{}
		s.buckets[key] = a
	}
	a.count++
	a.sumMS += ms
	if ms > a.maxMS {
		a.maxMS = ms
	}
	s.mu.Unlock()
}

func (s *Stats) Snapshot() []model.HTTPMetricSample {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]model.HTTPMetricSample, 0, len(s.buckets))
	for k, a := range s.buckets {
		out = append(out, model.HTTPMetricSample{
			Bucket: k.bucket, Route: k.route, Method: k.method,
			StatusClass: k.statusClass, Count: a.count,
			SumLatencyMS: int64(a.sumMS), MaxLatencyMS: a.maxMS,
		})
	}
	s.buckets = map[statKey]*agg{}
	return out
}

// Collector writes one metric sample per minute and raises deduplicated alerts.
type Collector struct {
	Store  *store.Store
	Cfg    *config.Config
	Mailer email.Sender
	Stats  *Stats

	started time.Time
}

func (c *Collector) Run(ctx context.Context) {
	c.started = time.Now()
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	c.tick(ctx)
	lastCleanup := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.tick(ctx)
			if time.Since(lastCleanup) > 6*time.Hour {
				if err := c.Store.DeleteOldMetrics(ctx, time.Now().AddDate(0, 0, -30)); err != nil {
					log.Printf("monitor: cleanup: %v", err)
				}
				lastCleanup = time.Now()
			}
		}
	}
}

func (c *Collector) tick(ctx context.Context) {
	counts, err := c.Store.SystemCounts(ctx)
	if err != nil {
		log.Printf("monitor: counts: %v", err)
		return
	}
	samples := c.Stats.Snapshot()
	if len(samples) > 0 {
		if err := c.Store.FlushHTTPMetrics(ctx, samples); err != nil {
			log.Printf("monitor: flush http: %v", err)
		}
	}
	var requests, errors, sumMS int64
	for _, s := range samples {
		requests += int64(s.Count)
		sumMS += s.SumLatencyMS
		if s.StatusClass == "5xx" {
			errors += int64(s.Count)
		}
	}
	avg := 0
	if requests > 0 {
		avg = int(sumMS / requests)
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	disk := diskFree("/")
	m := model.MetricSample{
		SampledAt:            time.Now(),
		ActiveUsers24h:       counts.ActiveUsers24h,
		Signups24h:           counts.Signups24h,
		Games24h:             counts.Games24h,
		AnalysesDone24h:      counts.AnalysesDone24h,
		TrainAttempts24h:     counts.TrainAttempts24h,
		DocViews24h:          counts.DocViews24h,
		QueuePending:         counts.QueuePending,
		QueueRunning:         counts.QueueRunning,
		QueueFailed:          counts.QueueFailed,
		OldestPendingSeconds: counts.OldestPendingSecs,
		UsersTotal:           counts.UsersTotal,
		GamesTotal:           counts.GamesTotal,
		PuzzlesTotal:         counts.PuzzlesTotal,
		DBBytes:              counts.DBBytes,
		HeapBytes:            int64(mem.HeapAlloc),
		DiskFreeBytes:        disk,
		Goroutines:           runtime.NumGoroutine(),
		HTTPRequests:         requests,
		HTTP5xx:              errors,
		HTTPAvgMS:            avg,
		LLMTokens24h:         counts.LLMTokens24h,
	}
	if err := c.Store.RecordMetricSample(ctx, m); err != nil {
		log.Printf("monitor: record sample: %v", err)
	}
	c.checkAlerts(ctx, counts, disk)
}

func (c *Collector) checkAlerts(ctx context.Context, counts *store.SystemCounts, diskFree int64) {
	workerOK := false
	worker, _ := c.Store.WorkerHeartbeat(ctx, "worker")
	if worker == nil {
		if time.Since(c.started) > 2*time.Minute {
			c.raise(ctx, "worker_down", "critical", "The analysis worker has never reported a heartbeat.", nil)
		}
	} else if age := time.Since(worker.LastSeenAt); age > 2*time.Minute {
		c.raise(ctx, "worker_down", "critical",
			fmt.Sprintf("The analysis worker has not reported for %d minutes.", int(age.Minutes())),
			map[string]any{"last_seen_at": worker.LastSeenAt})
	} else {
		workerOK = true
	}
	if workerOK {
		_ = c.Store.ResolveAlertsByKind(ctx, "worker_down")
	}

	queueOK := counts.QueuePending == 0 || counts.OldestPendingSecs <= 1800
	if !queueOK {
		c.raise(ctx, "queue_stalled", "warning",
			fmt.Sprintf("%d queued job(s); the oldest has waited %d minutes.",
				counts.QueuePending, counts.OldestPendingSecs/60),
			map[string]any{"pending": counts.QueuePending, "oldest_seconds": counts.OldestPendingSecs})
	} else {
		_ = c.Store.ResolveAlertsByKind(ctx, "queue_stalled")
	}

	if failed, err := c.Store.FailedJobsSince(ctx, time.Now().Add(-time.Hour)); err == nil {
		if failed > 10 {
			c.raise(ctx, "job_failures", "warning",
				fmt.Sprintf("%d jobs failed in the last hour.", failed), map[string]any{"failed_1h": failed})
		} else {
			_ = c.Store.ResolveAlertsByKind(ctx, "job_failures")
		}
	}

	if diskFree > 0 && diskFree < 2<<30 {
		c.raise(ctx, "disk_low", "warning",
			fmt.Sprintf("Only %.1f GB of disk space remain.", float64(diskFree)/(1<<30)),
			map[string]any{"disk_free_bytes": diskFree})
	} else if diskFree > 0 {
		_ = c.Store.ResolveAlertsByKind(ctx, "disk_low")
	}

	if requests, errors, err := c.Store.HTTPErrorTotals(ctx, time.Now().Add(-10*time.Minute)); err == nil {
		if requests > 50 && errors*100/requests >= 5 {
			c.raise(ctx, "http_errors", "warning",
				fmt.Sprintf("%d of %d requests (%.0f%%) returned 5xx in the last 10 minutes.",
					errors, requests, float64(errors)*100/float64(requests)),
				map[string]any{"requests": requests, "errors": errors})
		} else {
			_ = c.Store.ResolveAlertsByKind(ctx, "http_errors")
		}
	}
}

func (c *Collector) raise(ctx context.Context, kind, severity, message string, details any) {
	if exists, err := c.Store.RecentAlertExists(ctx, kind, time.Now().Add(-30*time.Minute)); err == nil && exists {
		return
	}
	alertAge, ageErr := c.Store.LatestAlertAge(ctx, kind)
	if ageErr != nil {
		log.Printf("monitor: alert cooldown %s: %v", kind, ageErr)
	}
	id, err := c.Store.AddAdminAlert(ctx, kind, severity, message, details)
	if err != nil {
		log.Printf("monitor: alert %s: %v", kind, err)
		return
	}
	if alertAge < 6*time.Hour {
		return
	}
	sent := false
	for _, to := range c.Cfg.AdminEmails {
		msg := email.Alert(to, "ChessOrbit alert: "+kind, message, c.Cfg.BrandName)
		providerID, sendErr := c.Mailer.Send(ctx, msg)
		status, errMsg := "sent", ""
		if sendErr != nil {
			status, errMsg = "failed", sendErr.Error()
		} else {
			sent = true
		}
		_ = c.Store.LogEmail(ctx, nil, to, "alert", c.Mailer.Name(), providerID, status, errMsg)
	}
	if sent {
		_ = c.Store.MarkAlertNotified(ctx, id)
	} else if len(c.Cfg.AdminEmails) == 0 {
		log.Printf("monitor: %s alert (no ADMIN_EMAILS configured): %s", severity, message)
	}
}

func diskFree(path string) int64 {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0
	}
	return int64(stat.Bavail) * int64(stat.Bsize)
}
