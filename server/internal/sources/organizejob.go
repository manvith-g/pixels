package sources

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"pixels/server/internal/processing"
)

// OrganizeArgs recomputes a folder's moments, duplicate groups and clutter flags.
// It runs after listing and re-runs (snoozing) until all thumbnails exist, because
// near-duplicate detection needs their perceptual hashes.
type OrganizeArgs struct {
	SourceID string `json:"source_id"`
}

func (OrganizeArgs) Kind() string { return "organize_source" }

func (OrganizeArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 5,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByPeriod: 30 * time.Second},
	}
}

type OrganizeWorker struct {
	river.WorkerDefaults[OrganizeArgs]
	Pool *pgxpool.Pool
}

func (w *OrganizeWorker) Timeout(*river.Job[OrganizeArgs]) time.Duration { return 10 * time.Minute }

type orgRow struct {
	fileID     string
	takenAt    *time.Time
	dateSource string
	md5        *string
	phash      *int64
	width      *int
	height     *int
	size       *int64
	name, mime string
	hasCamera  bool
	isClutter  bool
}

func (w *OrganizeWorker) Work(ctx context.Context, job *river.Job[OrganizeArgs]) error {
	src := job.Args.SourceID
	rows, err := w.Pool.Query(ctx, `
		SELECT df.id, df.taken_at, df.taken_at_source, df.md5, df.phash, df.width, df.height, df.size_bytes,
		       df.name, df.mime_type, (df.camera_make IS NOT NULL OR df.camera_model IS NOT NULL), df.is_clutter
		FROM source_items si JOIN drive_files df ON df.id = si.file_id
		WHERE si.source_id = $1 AND si.status = 'available'`, src)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (orgRow, error) {
		var o orgRow
		err := r.Scan(&o.fileID, &o.takenAt, &o.dateSource, &o.md5, &o.phash, &o.width, &o.height, &o.size,
			&o.name, &o.mime, &o.hasCamera, &o.isClutter)
		return o, err
	})
	if err != nil {
		return err
	}

	// Compute everything in memory (pure functions in processing).
	timed := make([]processing.Timed, 0, len(items))
	cands := make([]processing.DupCandidate, 0, len(items))
	var clutterIDs []string
	var clutterVals []bool
	for _, it := range items {
		var t time.Time
		if it.takenAt != nil {
			t = *it.takenAt
		}
		timed = append(timed, processing.Timed{ID: it.fileID, T: t})
		c := processing.DupCandidate{ID: it.fileID, PHash: it.phash, T: t, HasEXIF: it.dateSource == processing.DateEXIF}
		if it.md5 != nil {
			c.MD5 = *it.md5
		}
		if it.width != nil && it.height != nil {
			c.Pixels = int64(*it.width) * int64(*it.height)
		}
		if it.size != nil {
			c.SizeByte = *it.size
		}
		cands = append(cands, c)

		w, h := 0, 0
		if it.width != nil && it.height != nil {
			w, h = *it.width, *it.height
		}
		if cl := processing.IsClutter(it.name, it.mime, it.hasCamera, w, h); cl != it.isClutter {
			clutterIDs = append(clutterIDs, it.fileID)
			clutterVals = append(clutterVals, cl)
		}
	}
	moments := processing.GroupMoments(timed)
	dups := processing.GroupDuplicates(cands)

	// Write it all in one transaction so the gallery never sees a half-updated state.
	tx, err := w.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if len(clutterIDs) > 0 {
		if _, err := tx.Exec(ctx, `
			UPDATE drive_files df SET is_clutter = v.c, updated_at = now()
			FROM unnest($1::uuid[], $2::bool[]) AS v(id, c) WHERE df.id = v.id`, clutterIDs, clutterVals); err != nil {
			return fmt.Errorf("clutter: %w", err)
		}
	}

	if _, err := tx.Exec(ctx, `DELETE FROM moments WHERE source_id = $1`, src); err != nil {
		return err
	}
	var mIDs []string
	var mStarts, mEnds []time.Time
	var mCounts []int32
	var fileIDs, fileMoments []string
	for _, m := range moments {
		id := uuid.NewString()
		mIDs = append(mIDs, id)
		mStarts = append(mStarts, m.Start)
		mEnds = append(mEnds, m.End)
		mCounts = append(mCounts, int32(len(m.IDs)))
		for _, f := range m.IDs {
			fileIDs = append(fileIDs, f)
			fileMoments = append(fileMoments, id)
		}
	}
	if len(mIDs) > 0 {
		if _, err := tx.Exec(ctx, `
			INSERT INTO moments (id, source_id, starts_at, ends_at, item_count)
			SELECT v.id, $1, v.s, v.e, v.c FROM unnest($2::uuid[], $3::timestamptz[], $4::timestamptz[], $5::int[]) AS v(id, s, e, c)`,
			src, mIDs, mStarts, mEnds, mCounts); err != nil {
			return fmt.Errorf("moments: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE source_items si SET moment_id = v.m
			FROM unnest($2::uuid[], $3::uuid[]) AS v(f, m)
			WHERE si.source_id = $1 AND si.file_id = v.f`, src, fileIDs, fileMoments); err != nil {
			return fmt.Errorf("assign moments: %w", err)
		}
	}

	ids := make([]string, len(items))
	groups := make([]string, len(items))
	primary := make([]bool, len(items))
	counts := make([]int32, len(items))
	for i, it := range items {
		ids[i] = it.fileID
		primary[i] = true
		counts[i] = 1
		if g, ok := dups.Group[it.fileID]; ok {
			groups[i] = g
			primary[i] = dups.Primary[it.fileID]
			counts[i] = int32(dups.Size[g])
		}
	}
	if len(ids) > 0 {
		if _, err := tx.Exec(ctx, `
			UPDATE source_items si
			SET duplicate_group_id = NULLIF(v.g, '')::uuid, is_dup_primary = v.p, dup_count = v.c
			FROM unnest($2::uuid[], $3::text[], $4::bool[], $5::int[]) AS v(f, g, p, c)
			WHERE si.source_id = $1 AND si.file_id = v.f`, src, ids, groups, primary, counts); err != nil {
			return fmt.Errorf("duplicates: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	// Near-duplicates need every thumbnail's hash: check again shortly if some are pending.
	var pending int
	if err := w.Pool.QueryRow(ctx, `
		SELECT count(*) FROM source_items si JOIN drive_files df ON df.id = si.file_id
		WHERE si.source_id = $1 AND si.status = 'available' AND df.thumb_status = 'pending'`, src).Scan(&pending); err != nil {
		return err
	}
	if pending > 0 {
		return river.JobSnooze(15 * time.Second)
	}
	return nil
}

// EnqueueOrganizeAll queues organizing for every ready folder (on startup: picks up
// folders imported before this feature existed, and is cheap to re-run).
func EnqueueOrganizeAll(ctx context.Context, pool *pgxpool.Pool, q *river.Client[pgx.Tx]) (int, error) {
	rows, err := pool.Query(ctx, `SELECT id FROM sources WHERE status = 'ready'`)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	var params []river.InsertManyParams
	for _, id := range ids {
		params = append(params, river.InsertManyParams{Args: OrganizeArgs{SourceID: id}})
	}
	if len(params) == 0 {
		return 0, nil
	}
	_, err = q.InsertMany(ctx, params)
	return len(ids), err
}
