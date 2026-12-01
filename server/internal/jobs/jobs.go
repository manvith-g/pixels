// Package jobs runs background work (Drive listing, thumbnails, post-processing) on River,
// a job queue stored in Postgres.
package jobs

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
)

// Migrate creates/updates River's own tables.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	m, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		return err
	}
	_, err = m.Migrate(ctx, rivermigrate.DirectionUp, nil)
	return err
}

// NewClient builds the River client. If runWorkers is false it can only enqueue jobs.
func NewClient(pool *pgxpool.Pool, workers *river.Workers, runWorkers bool) (*river.Client[pgx.Tx], error) {
	cfg := &river.Config{Workers: workers}
	if runWorkers {
		cfg.Queues = map[string]river.QueueConfig{
			river.QueueDefault: {MaxWorkers: 10},
			"import":           {MaxWorkers: 4}, // folder listings
			"thumbs":           {MaxWorkers: 4}, // ×6 concurrent downloads per job
		}
	}
	return river.NewClient(riverpgxv5.New(pool), cfg)
}
