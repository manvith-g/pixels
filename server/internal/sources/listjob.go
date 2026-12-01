package sources

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	gdrive "google.golang.org/api/drive/v3"

	"pixels/server/internal/drive"
	"pixels/server/internal/processing"
	"pixels/server/internal/thumbs"
)

// ListArgs is the background job that walks a Drive folder (and subfolders) and saves
// every photo/video's Drive ID and metadata.
type ListArgs struct {
	SourceID string `json:"source_id"`
	RunID    string `json:"run_id"`
}

func (ListArgs) Kind() string { return "list_source" }

func (ListArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 3, Queue: "import"}
}

type ListWorker struct {
	river.WorkerDefaults[ListArgs]
	Pool *pgxpool.Pool
	// Drive returns the client that can read a source (API key or owner token).
	Drive func(ctx context.Context, sourceID string) (*drive.Client, error)
}

const maxDepth = 20

// Timeout: big folders can take several minutes (the default is 1 minute).
func (w *ListWorker) Timeout(*river.Job[ListArgs]) time.Duration { return 2 * time.Hour }

func (w *ListWorker) Work(ctx context.Context, job *river.Job[ListArgs]) error {
	a := job.Args
	var folderID string
	var resourceKey *string
	err := w.Pool.QueryRow(ctx,
		`SELECT drive_folder_id, resource_key FROM sources WHERE id = $1`, a.SourceID).Scan(&folderID, &resourceKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // folder was removed while queued
	}
	if err != nil {
		return err
	}
	key := ""
	if resourceKey != nil {
		key = *resourceKey
	}
	client, err := w.Drive(ctx, a.SourceID)
	if err == nil {
		// Drive's list call returns an EMPTY result (not an error) for folders we can no
		// longer see, which would look like "everything was deleted". Check access first.
		_, err = client.GetFolder(ctx, folderID, key)
	}
	var res walkResult
	if err == nil {
		res, err = w.walk(ctx, client, a, folderID, key)
	}
	switch {
	case err == nil:
		if err = w.reconcile(ctx, a, res); err != nil {
			return err
		}
		_, err = w.Pool.Exec(ctx, `
			WITH c AS (SELECT count(*) AS n FROM source_items WHERE source_id = $1 AND status = 'available')
			UPDATE sources SET status = 'ready', last_synced_at = now(), item_count = (SELECT n FROM c) WHERE id = $1;`,
			a.SourceID)
		if err == nil {
			_, err = w.Pool.Exec(ctx, `UPDATE import_runs SET status = 'done', finished_at = now() WHERE id = $1`, a.RunID)
		}
		if err == nil {
			// Group into moments, find duplicates and screenshots.
			_, err = river.ClientFromContext[pgx.Tx](ctx).Insert(ctx, OrganizeArgs{SourceID: a.SourceID}, nil)
		}
		return err
	case errors.Is(err, drive.ErrNoAccess):
		w.fail(ctx, a, "no_access", err)
		return nil // retrying won't help
	default:
		if job.Attempt >= job.MaxAttempts {
			w.fail(ctx, a, "error", err)
		}
		return err
	}
}

func (w *ListWorker) fail(ctx context.Context, a ListArgs, status string, cause error) {
	slog.Warn("import failed", "source", a.SourceID, "err", cause)
	_, _ = w.Pool.Exec(ctx, `UPDATE sources SET status = $2 WHERE id = $1`, a.SourceID, status)
	_, _ = w.Pool.Exec(ctx, `UPDATE import_runs SET status = 'failed', finished_at = now() WHERE id = $1`, a.RunID)
	_, _ = w.Pool.Exec(ctx, `INSERT INTO import_errors (run_id, reason) VALUES ($1, $2)`, a.RunID, cause.Error())
}

type folderRef struct {
	driveID, key, path, dbID string
	depth                    int
}

// walkResult says which folders were read completely, so a refresh only marks photos
// as gone from Drive where we actually looked.
type walkResult struct {
	completeFolders []string // source_folders ids listed to the last page
	failedFolders   int
}

// reconcile marks photos not seen in this run as missing (deleted or moved out in Drive)
// and records what changed. Photos in subfolders we failed to read are left alone. If
// every folder was read, photos in subfolders that no longer exist are marked too.
func (w *ListWorker) reconcile(ctx context.Context, a ListArgs, res walkResult) error {
	var startedAt time.Time
	if err := w.Pool.QueryRow(ctx, `SELECT started_at FROM import_runs WHERE id = $1`, a.RunID).Scan(&startedAt); err != nil {
		return err
	}
	tag, err := w.Pool.Exec(ctx, `
		UPDATE source_items SET status = 'missing'
		WHERE source_id = $1 AND status = 'available' AND last_seen_at < $2
		  AND ($3 OR folder_id = ANY($4::uuid[]))`,
		a.SourceID, startedAt, res.failedFolders == 0, res.completeFolders)
	if err != nil {
		return err
	}
	_, err = w.Pool.Exec(ctx, `
		UPDATE import_runs SET removed = $2,
		       added = (SELECT count(*) FROM source_items WHERE source_id = $3 AND first_seen_at >= $4)
		WHERE id = $1`, a.RunID, tag.RowsAffected(), a.SourceID, startedAt)
	return err
}

// walk lists folders breadth-first, saving media page by page so the UI fills in live.
func (w *ListWorker) walk(ctx context.Context, client *drive.Client, a ListArgs, rootID, rootKey string) (walkResult, error) {
	var res walkResult
	rootDB, err := w.upsertFolder(ctx, a.SourceID, rootID, "")
	if err != nil {
		return res, err
	}
	queue := []folderRef{{driveID: rootID, key: rootKey, dbID: rootDB}}
	seen := map[string]bool{rootID: true}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		token := ""
		children := 0
		for {
			page, err := client.ListChildren(ctx, cur.driveID, cur.key, token)
			if err != nil {
				if cur.driveID == rootID {
					return res, err
				}
				// A subfolder we can't read: note it and keep going.
				w.recordError(ctx, a.RunID, cur.driveID, cur.path, err.Error())
				res.failedFolders++
				break
			}
			children += len(page.Files)
			var media []*gdrive.File
			for _, f := range page.Files {
				switch {
				case f.MimeType == drive.FolderMime:
					if seen[f.Id] || cur.depth+1 > maxDepth {
						continue
					}
					seen[f.Id] = true
					p := path.Join(cur.path, f.Name)
					dbID, err := w.upsertFolder(ctx, a.SourceID, f.Id, p)
					if err != nil {
						return res, err
					}
					queue = append(queue, folderRef{driveID: f.Id, key: f.ResourceKey, path: p, dbID: dbID, depth: cur.depth + 1})
				case drive.IsMedia(f.MimeType):
					media = append(media, f)
				}
			}
			if err := w.saveMedia(ctx, a.SourceID, cur.dbID, media); err != nil {
				return res, err
			}
			if _, err := w.Pool.Exec(ctx, `
				WITH c AS (SELECT count(*) AS n FROM source_items WHERE source_id = $1 AND status = 'available')
				UPDATE import_runs SET listed = (SELECT n FROM c) WHERE id = $2`, a.SourceID, a.RunID); err != nil {
				return res, err
			}
			if _, err := w.Pool.Exec(ctx, `
				UPDATE sources SET item_count = (SELECT listed FROM import_runs WHERE id = $2) WHERE id = $1`,
				a.SourceID, a.RunID); err != nil {
				return res, err
			}
			if page.NextPageToken == "" {
				ok, err := w.trustEmpty(ctx, client, cur, children)
				if err != nil {
					return res, err
				}
				if ok {
					res.completeFolders = append(res.completeFolders, cur.dbID)
				} else {
					w.recordError(ctx, a.RunID, cur.driveID, cur.path, "subfolder is no longer accessible")
					res.failedFolders++
				}
				break
			}
			token = page.NextPageToken
		}
	}
	return res, nil
}

// trustEmpty decides whether a fully listed folder's result can be used to mark photos
// as gone. An empty listing of a folder that used to hold photos may just mean we lost
// access to it (Drive doesn't say), so double-check before trusting it.
func (w *ListWorker) trustEmpty(ctx context.Context, client *drive.Client, f folderRef, children int) (bool, error) {
	if children > 0 {
		return true, nil
	}
	var had bool
	if err := w.Pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM source_items WHERE folder_id = $1 AND status = 'available')`, f.dbID).Scan(&had); err != nil {
		return false, err
	}
	if !had {
		return true, nil
	}
	_, err := client.GetFolder(ctx, f.driveID, f.key)
	if errors.Is(err, drive.ErrNoAccess) {
		return false, nil
	}
	return err == nil, err
}

func (w *ListWorker) upsertFolder(ctx context.Context, sourceID, driveID, p string) (string, error) {
	var id string
	err := w.Pool.QueryRow(ctx, `
		INSERT INTO source_folders (source_id, drive_folder_id, path) VALUES ($1, $2, $3)
		ON CONFLICT (source_id, drive_folder_id) DO UPDATE SET path = EXCLUDED.path
		RETURNING id`, sourceID, driveID, p).Scan(&id)
	return id, err
}

func (w *ListWorker) recordError(ctx context.Context, runID, driveID, name, reason string) {
	_, _ = w.Pool.Exec(ctx,
		`INSERT INTO import_errors (run_id, drive_file_id, name, reason) VALUES ($1, $2, $3, $4)`,
		runID, driveID, name, reason)
	_, _ = w.Pool.Exec(ctx, `UPDATE import_runs SET failed = failed + 1 WHERE id = $1`, runID)
}

const upsertMediaSQL = `
WITH f AS (
	INSERT INTO drive_files (drive_file_id, name, mime_type, size_bytes, md5, width, height, rotation,
		taken_at, taken_at_source, camera_make, camera_model, lat, lng, duration_ms,
		drive_created_at, drive_modified_at, owner_name)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
	ON CONFLICT (drive_file_id) DO UPDATE SET
		name = EXCLUDED.name, mime_type = EXCLUDED.mime_type, size_bytes = EXCLUDED.size_bytes,
		md5 = EXCLUDED.md5, width = EXCLUDED.width, height = EXCLUDED.height, rotation = EXCLUDED.rotation,
		taken_at = EXCLUDED.taken_at, taken_at_source = EXCLUDED.taken_at_source,
		camera_make = EXCLUDED.camera_make, camera_model = EXCLUDED.camera_model,
		lat = EXCLUDED.lat, lng = EXCLUDED.lng, duration_ms = EXCLUDED.duration_ms,
		drive_created_at = EXCLUDED.drive_created_at, owner_name = EXCLUDED.owner_name,
		thumb_status = CASE WHEN drive_files.drive_modified_at IS DISTINCT FROM EXCLUDED.drive_modified_at
		                    THEN 'pending' ELSE drive_files.thumb_status END,
		drive_modified_at = EXCLUDED.drive_modified_at,
		updated_at = now()
	RETURNING id
)
INSERT INTO source_items (source_id, file_id, folder_id)
SELECT $19, id, $20 FROM f
ON CONFLICT (source_id, file_id) DO UPDATE SET
	status = 'available', last_seen_at = now(), folder_id = EXCLUDED.folder_id`

// saveMedia upserts one page of files in a single round trip.
func (w *ListWorker) saveMedia(ctx context.Context, sourceID, folderDBID string, files []*gdrive.File) error {
	if len(files) == 0 {
		return nil
	}
	b := &pgx.Batch{}
	for _, f := range files {
		m := extract(f)
		b.Queue(upsertMediaSQL,
			f.Id, f.Name, f.MimeType, nz64(f.Size), nzs(f.Md5Checksum), m.width, m.height, m.rotation,
			m.takenAt, m.dateSource, m.cameraMake, m.cameraModel, m.lat, m.lng, m.durationMs,
			m.created, m.modified, m.owner, sourceID, folderDBID)
	}
	if err := w.Pool.SendBatch(ctx, b).Close(); err != nil {
		return fmt.Errorf("save media: %w", err)
	}

	// Queue thumbnails for files that don't have them yet (files another user already
	// imported are reused).
	driveIDs := make([]string, len(files))
	for i, f := range files {
		driveIDs[i] = f.Id
	}
	rows, err := w.Pool.Query(ctx,
		`SELECT id FROM drive_files WHERE drive_file_id = ANY($1) AND thumb_status = 'pending'`, driveIDs)
	if err != nil {
		return err
	}
	pending, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	return thumbs.Enqueue(ctx, river.ClientFromContext[pgx.Tx](ctx), sourceID, pending)
}

type meta struct {
	width, height           *int64
	rotation                int64
	takenAt                 *time.Time
	dateSource              string
	cameraMake, cameraModel *string
	lat, lng                *float64
	durationMs              *int64
	created, modified       *time.Time
	owner                   *string
}

func extract(f *gdrive.File) meta {
	var m meta
	created := parseTime(f.CreatedTime)
	m.created = created
	m.modified = parseTime(f.ModifiedTime)
	if len(f.Owners) > 0 {
		m.owner = nzs(f.Owners[0].DisplayName)
	}

	exif := ""
	if im := f.ImageMediaMetadata; im != nil {
		m.width, m.height = nz64(im.Width), nz64(im.Height)
		m.rotation = im.Rotation
		// Drive's rotation counts clockwise quarter turns; store displayed dimensions.
		if im.Rotation%2 == 1 {
			m.width, m.height = m.height, m.width
		}
		exif = im.Time
		m.cameraMake, m.cameraModel = nzs(im.CameraMake), nzs(im.CameraModel)
		if loc := im.Location; loc != nil && (loc.Latitude != 0 || loc.Longitude != 0) {
			m.lat, m.lng = &loc.Latitude, &loc.Longitude
		}
	}
	if vm := f.VideoMediaMetadata; vm != nil {
		m.width, m.height = nz64(vm.Width), nz64(vm.Height)
		m.durationMs = nz64(vm.DurationMillis)
	}

	var dc time.Time
	if created != nil {
		dc = *created
	}
	t, src := processing.ResolveTakenAt(exif, f.Name, dc)
	m.dateSource = src
	if !t.IsZero() {
		m.takenAt = &t
	}
	return m
}

func parseTime(s string) *time.Time {
	if s == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil
	}
	return &t
}

func nz64(v int64) *int64 {
	if v == 0 {
		return nil
	}
	return &v
}

func nzs(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}
