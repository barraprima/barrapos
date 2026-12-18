// Package queue wraps River, the Postgres-backed job queue.
package queue

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/barraprima/barrapos/backend/internal/platform/logx"
	"github.com/barraprima/barrapos/backend/internal/platform/requestid"
)

// Client is the River client used by every role.
type Client = river.Client[pgx.Tx]

// Meta is embedded in every job's arguments so the request ID that
// started the work follows it into the worker's logs.
type Meta struct {
	RequestID string `json:"request_id"`
}

// MetaFrom builds Meta from the current context.
func MetaFrom(ctx context.Context) Meta { return Meta{RequestID: requestid.From(ctx)} }

// JobContext returns ctx with the job's request ID and a logger that
// carries request_id, job_id and job_kind.
func JobContext(ctx context.Context, m Meta, jobID int64, kind string) context.Context {
	id := m.RequestID
	if id == "" {
		id = requestid.New()
	}
	ctx = logx.WithRequest(requestid.With(ctx, id))
	l := logx.Ctx(ctx).With().Int64("job_id", jobID).Str("job_kind", kind).Logger()
	return l.WithContext(ctx)
}

// New creates a River client. With run=false the client only inserts jobs
// (ingress, api, push); with run=true it also works them (worker).
func New(pool *pgxpool.Pool, workers *river.Workers, run bool, maxWorkers int, periodic []*river.PeriodicJob) (*Client, error) {
	cfg := &river.Config{
		Workers: workers,
		Logger:  slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
	}
	if run {
		cfg.Queues = map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: maxWorkers}}
		// Announcements are latency-sensitive (p95 < 5 s from webhook to
		// sound), so new jobs are picked up quickly.
		cfg.FetchCooldown = 20 * time.Millisecond
		cfg.FetchPollInterval = 200 * time.Millisecond
		cfg.PeriodicJobs = periodic
	}
	return river.NewClient(riverpgxv5.New(pool), cfg)
}
