package thumbs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"golang.org/x/sync/errgroup"

	"pixels/server/internal/drive"
	"pixels/server/internal/storage"
)

// Args generates thumbnails for a batch of drive_files rows. SourceID says whose Drive
// credential to use.
type Args struct {
	SourceID string   `json:"source_id"`
	FileIDs  []string `json:"file_ids"`
}

func (Args) Kind() string { return "thumbnails" }

func (Args) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 4, Queue: "thumbs"}
}

const (
	batchSize   = 20
	concurrency = 6
	// Originals we may download and decode ourselves when Drive has no preview.
	maxDecodeBytes = 40 << 20
)

// DriveFor returns the Drive client that can read a given source's files.
type DriveFor func(ctx context.Context, sourceID string) (*drive.Client, error)

type Worker struct {
	river.WorkerDefaults[Args]
	Pool  *pgxpool.Pool
	Store storage.Store
	Drive DriveFor
}

func (w *Worker) Timeout(*river.Job[Args]) time.Duration { return 10 * time.Minute }

type fileRow struct {
	id, driveID, mime string
	size              *int64
	width, height     *int
}

func (w *Worker) Work(ctx context.Context, job *river.Job[Args]) error {
	client, err := w.Drive(ctx, job.Args.SourceID)
	if err != nil {
		return err
	}
	rows, err := w.Pool.Query(ctx, `
		SELECT id, drive_file_id, mime_type, size_bytes, width, height
		FROM drive_files WHERE id = ANY($1) AND thumb_status = 'pending'`, job.Args.FileIDs)
	if err != nil {
		return err
	}
	files, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (fileRow, error) {
		var f fileRow
		err := r.Scan(&f.id, &f.driveID, &f.mime, &f.size, &f.width, &f.height)
		return f, err
	})
	if err != nil {
		return err
	}

	lastAttempt := job.Attempt >= job.MaxAttempts
	var transient atomic.Int32
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(concurrency)
	for _, f := range files {
		g.Go(func() error {
			err := w.one(gctx, client, f)
			switch {
			case err == nil:
			case isPermanent(err) || lastAttempt:
				slog.Warn("thumbnail failed", "file", f.driveID, "err", err)
				_, dbErr := w.Pool.Exec(ctx, `UPDATE drive_files SET thumb_status = 'failed', updated_at = now() WHERE id = $1`, f.id)
				return dbErr
			default:
				transient.Add(1) // retried with the whole job; done files are skipped
			}
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return err
	}
	if n := transient.Load(); n > 0 {
		return fmt.Errorf("%d thumbnails failed temporarily", n)
	}
	return nil
}

type permanentErr struct{ error }

func isPermanent(err error) bool {
	var p permanentErr
	return errors.As(err, &p) || errors.Is(err, drive.ErrNoAccess)
}

func (w *Worker) one(ctx context.Context, client *drive.Client, f fileRow) error {
	body, err := client.FetchThumbnail(ctx, f.driveID, "", PreviewSize)
	if errors.Is(err, drive.ErrNoThumbnail) {
		// No Drive preview: decode the original ourselves if it's a format Go can read.
		if !decodable(f.mime) || (f.size != nil && *f.size > maxDecodeBytes) {
			return permanentErr{err}
		}
		resp, derr := client.Download(ctx, f.driveID, "", "")
		if derr != nil {
			return derr
		}
		body = resp.Body
	} else if err != nil {
		return err
	}
	defer body.Close()

	res, err := Process(io.LimitReader(body, maxDecodeBytes))
	if err != nil {
		return permanentErr{err}
	}

	gridKey := fmt.Sprintf("thumbs/%s/grid.jpg", f.driveID)
	previewKey := fmt.Sprintf("thumbs/%s/preview.jpg", f.driveID)
	if err := w.Store.Put(ctx, gridKey, res.Grid, "image/jpeg"); err != nil {
		return err
	}
	if err := w.Store.Put(ctx, previewKey, res.Preview, "image/jpeg"); err != nil {
		return err
	}

	width, height := displayDims(f.width, f.height, res.Width, res.Height)
	_, err = w.Pool.Exec(ctx, `
		UPDATE drive_files SET thumb_status = 'done', grid_key = $2, preview_key = $3,
		       blurhash = $4, phash = $5, width = $6, height = $7, updated_at = now()
		WHERE id = $1`, f.id, gridKey, previewKey, res.BlurHash, res.PHash, width, height)
	return err
}

// displayDims keeps the real pixel size from Drive metadata but trusts the rendered
// preview's orientation (Drive's rotation metadata is not always reliable).
func displayDims(w, h *int, tw, th int) (int, int) {
	if w == nil || h == nil || *w == 0 || *h == 0 {
		return tw, th
	}
	if (*w > *h) != (tw > th) && *w != *h && tw != th {
		return *h, *w
	}
	return *w, *h
}

func decodable(mime string) bool {
	switch strings.ToLower(mime) {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return true
	}
	return false
}

// ---------- enqueueing ----------

// Enqueue queues thumbnail jobs for the given drive_files ids in batches.
func Enqueue(ctx context.Context, q *river.Client[pgx.Tx], sourceID string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	var params []river.InsertManyParams
	for i := 0; i < len(ids); i += batchSize {
		end := min(i+batchSize, len(ids))
		params = append(params, river.InsertManyParams{Args: Args{SourceID: sourceID, FileIDs: ids[i:end]}})
	}
	_, err := q.InsertMany(ctx, params)
	return err
}

// RequeuePending queues jobs for any files still waiting for thumbnails (e.g. after a
// restart, or files imported before thumbnails existed). Files already done are skipped
// by the worker, so an occasional duplicate job is harmless.
func RequeuePending(ctx context.Context, pool *pgxpool.Pool, q *river.Client[pgx.Tx]) (int, error) {
	rows, err := pool.Query(ctx, `
		SELECT DISTINCT ON (df.id) si.source_id, df.id
		FROM drive_files df JOIN source_items si ON si.file_id = df.id
		WHERE df.thumb_status = 'pending'
		  AND NOT EXISTS (
			SELECT 1 FROM river_job j
			WHERE j.kind = 'thumbnails' AND j.state IN ('available', 'running', 'retryable', 'scheduled')
			  AND j.args->'file_ids' ? df.id::text)
		ORDER BY df.id`)
	if err != nil {
		return 0, err
	}
	bySource := map[string][]string{}
	total := 0
	for rows.Next() {
		var src, id string
		if err := rows.Scan(&src, &id); err != nil {
			return 0, err
		}
		bySource[src] = append(bySource[src], id)
		total++
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for src, ids := range bySource {
		if err := Enqueue(ctx, q, src, ids); err != nil {
			return 0, err
		}
	}
	return total, nil
}
