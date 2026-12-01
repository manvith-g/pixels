package thumbs

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"pixels/server/internal/storage"
)

// GCArgs deletes Drive file records and thumbnails that no folder or album references any
// more (after a folder is removed or an account is deleted). Files still used by another
// user are kept.
type GCArgs struct{}

func (GCArgs) Kind() string { return "gc_files" }

func (GCArgs) InsertOpts() river.InsertOpts {
	// Several removals in a row only need one sweep.
	return river.InsertOpts{UniqueOpts: river.UniqueOpts{ByPeriod: time.Minute}}
}

type GCWorker struct {
	river.WorkerDefaults[GCArgs]
	Pool  *pgxpool.Pool
	Store storage.Store
}

const gcBatch = 1000

func (w *GCWorker) Work(ctx context.Context, job *river.Job[GCArgs]) error {
	total := 0
	for {
		keys, n, err := w.sweep(ctx)
		if err != nil {
			return err
		}
		for _, k := range keys {
			if err := w.Store.Delete(ctx, k); err != nil {
				slog.Warn("gc: delete thumbnail", "key", k, "err", err)
			}
		}
		total += n
		if n < gcBatch {
			break
		}
	}
	if total > 0 {
		slog.Info("gc: removed unused files", "count", total)
	}
	return nil
}

func (w *GCWorker) sweep(ctx context.Context) ([]string, int, error) {
	tx, err := w.Pool.Begin(ctx)
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback(ctx)

	const orphan = `NOT EXISTS (SELECT 1 FROM source_items si WHERE si.file_id = df.id)
	                AND NOT EXISTS (SELECT 1 FROM album_items ai WHERE ai.file_id = df.id)`
	// Favorites on a photo the user can no longer see would block the delete.
	if _, err := tx.Exec(ctx, `DELETE FROM favorites f USING drive_files df WHERE f.file_id = df.id AND `+orphan); err != nil {
		return nil, 0, err
	}
	rows, err := tx.Query(ctx, `
		DELETE FROM drive_files WHERE id IN (SELECT df.id FROM drive_files df WHERE `+orphan+` LIMIT $1)
		RETURNING grid_key, preview_key`, gcBatch)
	if err != nil {
		return nil, 0, err
	}
	var keys []string
	n := 0
	for rows.Next() {
		var g, p *string
		if err := rows.Scan(&g, &p); err != nil {
			return nil, 0, err
		}
		n++
		for _, k := range []*string{g, p} {
			if k != nil {
				keys = append(keys, *k)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	// Commit before touching storage: if this fails, files stay (harmless) rather than
	// rows pointing at deleted thumbnails.
	if err := tx.Commit(ctx); err != nil {
		return nil, 0, err
	}
	return keys, n, nil
}
