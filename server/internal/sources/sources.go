// Package sources manages a user's saved Drive folders ("sources") and their imports.
package sources

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"pixels/server/internal/access"
	"pixels/server/internal/drive"
	"pixels/server/internal/drivelink"
	"pixels/server/internal/thumbs"
)

var (
	ErrNeedsGoogleAccess = errors.New("this folder is private; sign in with Google to open it")
	ErrAccountNoAccess   = errors.New("your Google account does not have access to this folder")
	ErrNotFound          = errors.New("folder not found")
)

type Source struct {
	ID           string     `json:"id"`
	Title        string     `json:"title"`
	Link         string     `json:"link"`
	AccessMode   string     `json:"accessMode"`
	Status       string     `json:"status"`
	ItemCount    int        `json:"itemCount"`
	LastSyncedAt *time.Time `json:"lastSyncedAt"`
	CreatedAt    time.Time  `json:"createdAt"`
	CoverFileID  *string    `json:"coverFileId"` // first visible photo with a thumbnail
}

type Run struct {
	ID          string     `json:"id"`
	Kind        string     `json:"kind"`
	Status      string     `json:"status"`
	Listed      int        `json:"listed"`
	Thumbnailed int        `json:"thumbnailed"`
	Failed      int        `json:"failed"`
	Added       int        `json:"added"`   // refresh: photos new in Drive
	Removed     int        `json:"removed"` // refresh: photos gone from Drive
	StartedAt   time.Time  `json:"startedAt"`
	FinishedAt  *time.Time `json:"finishedAt"`
}

type Progress struct {
	Status        string `json:"status"`
	ItemCount     int    `json:"itemCount"`
	PendingThumbs int    `json:"pendingThumbs"`
	Run           *Run   `json:"run"`
}

// Active reports whether anything is still happening (listing or thumbnails).
func (p *Progress) Active() bool {
	return (p.Run != nil && p.Run.Status == "running") || p.PendingThumbs > 0
}

type Service struct {
	pool  *pgxpool.Pool
	queue *river.Client[pgx.Tx]
	drive *access.Resolver
}

func NewService(pool *pgxpool.Pool, queue *river.Client[pgx.Tx], resolver *access.Resolver) *Service {
	return &Service{pool: pool, queue: queue, drive: resolver}
}

// sourceCols works in SELECT ... FROM sources and in INSERT/UPDATE ... RETURNING.
const sourceCols = `id, title, original_link, access_mode, status, item_count, last_synced_at, created_at,
	(SELECT si.file_id FROM source_items si JOIN drive_files df ON df.id = si.file_id
	 WHERE si.source_id = sources.id AND si.status = 'available' AND si.is_dup_primary AND NOT si.hidden
	   AND NOT df.is_clutter AND df.thumb_status = 'done' AND df.mime_type LIKE 'image/%'
	 ORDER BY df.taken_at NULLS LAST, df.id LIMIT 1)`

func scanSource(row pgx.Row) (*Source, error) {
	var s Source
	err := row.Scan(&s.ID, &s.Title, &s.Link, &s.AccessMode, &s.Status, &s.ItemCount, &s.LastSyncedAt, &s.CreatedAt, &s.CoverFileID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &s, err
}

// Add saves a folder link for the user and starts importing it. If the user already
// saved this folder, the existing one is returned with existing=true.
//
// currentUserID is "" when nobody is signed in; ensureUser is then called (creating a
// guest) only once the folder is known to be readable.
func (s *Service) Add(ctx context.Context, currentUserID string, ensureUser func() (string, error), link string) (src *Source, existing bool, err error) {
	ref, err := drivelink.Parse(link)
	if err != nil {
		return nil, false, err
	}

	if currentUserID != "" {
		src, err = scanSource(s.pool.QueryRow(ctx,
			`SELECT `+sourceCols+` FROM sources WHERE user_id = $1 AND drive_folder_id = $2`, currentUserID, ref.ID))
		if err == nil {
			return src, true, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return nil, false, err
		}
	}

	// Public link first (works without signing in); otherwise read it as the user.
	mode := "public"
	folder, err := s.drive.Public().GetFolder(ctx, ref.ID, ref.ResourceKey)
	if errors.Is(err, drive.ErrNoAccess) {
		if currentUserID == "" {
			return nil, false, ErrNeedsGoogleAccess
		}
		userClient, uerr := s.drive.ForUser(ctx, currentUserID)
		if errors.Is(uerr, drive.ErrNoAccess) {
			return nil, false, ErrNeedsGoogleAccess // signed in, but Drive access not granted yet
		}
		if uerr != nil {
			return nil, false, uerr
		}
		folder, err = userClient.GetFolder(ctx, ref.ID, ref.ResourceKey)
		if errors.Is(err, drive.ErrNoAccess) {
			return nil, false, ErrAccountNoAccess
		}
		mode = "oauth"
	}
	if err != nil {
		return nil, false, fmt.Errorf("check folder: %w", err)
	}

	userID := currentUserID
	if userID == "" {
		if userID, err = ensureUser(); err != nil {
			return nil, false, err
		}
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback(ctx)

	var rk *string
	if ref.ResourceKey != "" {
		rk = &ref.ResourceKey
	}
	src, err = scanSource(tx.QueryRow(ctx, `
		INSERT INTO sources (user_id, drive_folder_id, resource_key, original_link, title, access_mode, status)
		VALUES ($1, $2, $3, $4, $5, $6, 'importing')
		RETURNING `+sourceCols,
		userID, ref.ID, rk, strings.TrimSpace(link), folder.Name, mode))
	if err != nil {
		return nil, false, err
	}
	if err := s.startRun(ctx, tx, src.ID, "import"); err != nil {
		return nil, false, err
	}
	return src, false, tx.Commit(ctx)
}

func (s *Service) startRun(ctx context.Context, tx pgx.Tx, sourceID, kind string) error {
	var runID string
	if err := tx.QueryRow(ctx,
		`INSERT INTO import_runs (source_id, kind) VALUES ($1, $2) RETURNING id`, sourceID, kind).Scan(&runID); err != nil {
		return err
	}
	_, err := s.queue.InsertTx(ctx, tx, ListArgs{SourceID: sourceID, RunID: runID}, nil)
	return err
}

func (s *Service) List(ctx context.Context, userID string) ([]*Source, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+sourceCols+` FROM sources WHERE user_id = $1 ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Source{}
	for rows.Next() {
		src, err := scanSource(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, src)
	}
	return out, rows.Err()
}

func (s *Service) Get(ctx context.Context, userID, id string) (*Source, error) {
	return scanSource(s.pool.QueryRow(ctx,
		`SELECT `+sourceCols+` FROM sources WHERE id = $1 AND user_id = $2`, id, userID))
}

func (s *Service) Rename(ctx context.Context, userID, id, title string) (*Source, error) {
	title = strings.TrimSpace(title)
	if title == "" || len(title) > 200 {
		return nil, errors.New("title must be 1–200 characters")
	}
	return scanSource(s.pool.QueryRow(ctx,
		`UPDATE sources SET title = $3 WHERE id = $1 AND user_id = $2 RETURNING `+sourceCols, id, userID, title))
}

// Remove deletes the saved folder from our app only. Nothing in Drive is touched.
func (s *Service) Remove(ctx context.Context, userID, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM sources WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	// Delete thumbnails nobody references any more (in the background).
	_, err = s.queue.Insert(ctx, thumbs.GCArgs{}, nil)
	return err
}

// ErrBusy means the folder is still being imported.
var ErrBusy = errors.New("this folder is still importing")

// Sync re-reads the folder in Drive: new photos are added, photos deleted in Drive are
// marked missing. If a refresh is already running, that run is returned.
func (s *Service) Sync(ctx context.Context, userID, id string) (*Run, error) {
	src, err := s.Get(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	// Serialize concurrent refresh clicks on this folder.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM sources WHERE id = $1 FOR UPDATE`, id); err != nil {
		return nil, err
	}
	var running Run
	err = tx.QueryRow(ctx, `
		SELECT id, kind, status, listed, started_at FROM import_runs
		WHERE source_id = $1 AND status = 'running' ORDER BY started_at DESC LIMIT 1`, id,
	).Scan(&running.ID, &running.Kind, &running.Status, &running.Listed, &running.StartedAt)
	if err == nil {
		return &running, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if src.Status == "importing" || src.Status == "pending" {
		return nil, ErrBusy
	}
	// A public link that stopped working (the owner turned off link sharing) can still be
	// read if this user's own Google account has access: switch to reading it as them.
	if src.AccessMode == "public" {
		if err := s.upgradeToOAuthIfNeeded(ctx, tx, userID, id); err != nil {
			return nil, err
		}
	}
	if err := s.startRun(ctx, tx, id, "sync"); err != nil {
		return nil, err
	}
	// A folder that lost access may have it again (e.g. re-shared, or Drive access re-granted).
	if _, err := tx.Exec(ctx, `UPDATE sources SET status = 'ready' WHERE id = $1 AND status IN ('no_access', 'error')`, id); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &Run{Kind: "sync", Status: "running", StartedAt: time.Now()}, nil
}

func (s *Service) upgradeToOAuthIfNeeded(ctx context.Context, tx pgx.Tx, userID, id string) error {
	var folderID string
	var key *string
	if err := tx.QueryRow(ctx, `SELECT drive_folder_id, resource_key FROM sources WHERE id = $1`, id).Scan(&folderID, &key); err != nil {
		return err
	}
	rk := ""
	if key != nil {
		rk = *key
	}
	_, err := s.drive.Public().GetFolder(ctx, folderID, rk)
	if !errors.Is(err, drive.ErrNoAccess) {
		return nil // still public (or a transient error the refresh itself will report)
	}
	userClient, err := s.drive.ForUser(ctx, userID)
	if err != nil {
		return nil // no Drive access granted: the refresh will mark it no_access
	}
	if _, err := userClient.GetFolder(ctx, folderID, rk); err != nil {
		return nil
	}
	_, err = tx.Exec(ctx, `UPDATE sources SET access_mode = 'oauth' WHERE id = $1`, id)
	return err
}

// Progress returns the folder status and its latest import run.
func (s *Service) Progress(ctx context.Context, userID, id string) (*Progress, error) {
	var p Progress
	var r Run
	var runID *string
	err := s.pool.QueryRow(ctx, `
		SELECT s.status, s.item_count,
		       (SELECT count(*) FROM source_items si JOIN drive_files df ON df.id = si.file_id
		         WHERE si.source_id = s.id AND si.status = 'available' AND df.thumb_status = 'pending'),
		       r.id, COALESCE(r.kind, ''), COALESCE(r.status, ''), COALESCE(r.listed, 0),
		       COALESCE(r.thumbnailed, 0), COALESCE(r.failed, 0), COALESCE(r.added, 0), COALESCE(r.removed, 0),
		       COALESCE(r.started_at, now()), r.finished_at
		FROM sources s
		LEFT JOIN LATERAL (
			SELECT * FROM import_runs WHERE source_id = s.id ORDER BY started_at DESC LIMIT 1
		) r ON true
		WHERE s.id = $1 AND s.user_id = $2`, id, userID,
	).Scan(&p.Status, &p.ItemCount, &p.PendingThumbs, &runID, &r.Kind, &r.Status, &r.Listed, &r.Thumbnailed, &r.Failed, &r.Added, &r.Removed, &r.StartedAt, &r.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if runID != nil {
		r.ID = *runID
		p.Run = &r
	}
	return &p, nil
}

type ImportError struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// Errors lists problems from the latest import run.
func (s *Service) Errors(ctx context.Context, userID, id string) ([]ImportError, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT COALESCE(e.name, ''), e.reason FROM import_errors e
		WHERE e.run_id = (
			SELECT r.id FROM import_runs r JOIN sources s ON s.id = r.source_id
			WHERE s.id = $1 AND s.user_id = $2 ORDER BY r.started_at DESC LIMIT 1)
		ORDER BY e.id LIMIT 500`, id, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ImportError{}
	for rows.Next() {
		var e ImportError
		if err := rows.Scan(&e.Name, &e.Reason); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func encodeCursor(t time.Time, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(t.UTC().Format(time.RFC3339Nano) + "|" + id))
}

func decodeCursor(c string) (time.Time, string, error) {
	b, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return time.Time{}, "", errors.New("invalid cursor")
	}
	ts, id, ok := strings.Cut(string(b), "|")
	if !ok {
		return time.Time{}, "", errors.New("invalid cursor")
	}
	t, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return time.Time{}, "", errors.New("invalid cursor")
	}
	return t, id, nil
}
