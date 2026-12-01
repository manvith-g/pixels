// Package albums manages user albums (references to Drive files, never copies) and the
// public share links that let anyone view an album without an account.
package albums

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pixels/server/internal/sources"
)

var (
	ErrNotFound   = errors.New("album not found")
	ErrBadTitle   = errors.New("title must be 1–200 characters")
	ErrTooMany    = errors.New("too many photos in one request")
	ErrShareGone  = errors.New("this link has expired or was turned off")
	ErrNotInAlbum = errors.New("photo is not in this album")
)

const maxBulk = 5000

type Album struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	CoverFileID *string   `json:"coverFileId"`
	ItemCount   int       `json:"itemCount"`
	ActiveLinks int       `json:"activeLinks"`
	SortMode    string    `json:"sortMode"` // "date" or "custom"
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

const albumCols = `
	a.id, a.title,
	COALESCE(a.cover_file_id, (SELECT ai.file_id FROM album_items ai JOIN drive_files df ON df.id = ai.file_id
	                           WHERE ai.album_id = a.id ORDER BY df.taken_at NULLS LAST, ai.position LIMIT 1)),
	(SELECT count(*) FROM album_items ai WHERE ai.album_id = a.id),
	(SELECT count(*) FROM share_links sl WHERE sl.album_id = a.id AND sl.revoked_at IS NULL
	                                       AND (sl.expires_at IS NULL OR sl.expires_at > now())),
	a.created_at, a.updated_at, a.sort_mode`

func scanAlbum(r pgx.Row) (*Album, error) {
	var a Album
	err := r.Scan(&a.ID, &a.Title, &a.CoverFileID, &a.ItemCount, &a.ActiveLinks, &a.CreatedAt, &a.UpdatedAt, &a.SortMode)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &a, err
}

func cleanTitle(t string) (string, error) {
	t = strings.TrimSpace(t)
	if t == "" || len(t) > 200 {
		return "", ErrBadTitle
	}
	return t, nil
}

func (s *Service) List(ctx context.Context, userID string) ([]*Album, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+albumCols+` FROM albums a WHERE a.user_id = $1 ORDER BY a.updated_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Album{}
	for rows.Next() {
		a, err := scanAlbum(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Service) Get(ctx context.Context, userID, id string) (*Album, error) {
	return scanAlbum(s.pool.QueryRow(ctx, `SELECT `+albumCols+` FROM albums a WHERE a.id = $1 AND a.user_id = $2`, id, userID))
}

// Create makes an album, optionally with photos already in it.
func (s *Service) Create(ctx context.Context, userID, title string, fileIDs []string) (*Album, error) {
	t, err := cleanTitle(title)
	if err != nil {
		return nil, err
	}
	var id string
	if err := s.pool.QueryRow(ctx, `INSERT INTO albums (user_id, title) VALUES ($1, $2) RETURNING id`, userID, t).Scan(&id); err != nil {
		return nil, err
	}
	if len(fileIDs) > 0 {
		if _, err := s.AddItems(ctx, userID, id, fileIDs); err != nil {
			return nil, err
		}
	}
	return s.Get(ctx, userID, id)
}

func (s *Service) Rename(ctx context.Context, userID, id, title string) (*Album, error) {
	t, err := cleanTitle(title)
	if err != nil {
		return nil, err
	}
	tag, err := s.pool.Exec(ctx, `UPDATE albums SET title = $3, updated_at = now() WHERE id = $1 AND user_id = $2`, id, userID, t)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return s.Get(ctx, userID, id)
}

// Delete removes the album (and its share links). Photos and Drive are untouched.
func (s *Service) Delete(ctx context.Context, userID, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM albums WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// AddItems adds photos the user can see. Each item remembers one of the user's folders
// containing it, whose credential is used to fetch the original later. Returns how many
// were newly added.
func (s *Service) AddItems(ctx context.Context, userID, id string, fileIDs []string) (int, error) {
	if len(fileIDs) > maxBulk {
		return 0, ErrTooMany
	}
	if _, err := s.Get(ctx, userID, id); err != nil {
		return 0, err
	}
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO album_items (album_id, file_id, source_id, position)
		SELECT $1, f.id, src.id,
		       COALESCE((SELECT max(position) FROM album_items WHERE album_id = $1), 0) + f.ord
		FROM unnest($3::uuid[]) WITH ORDINALITY AS f(id, ord)
		JOIN LATERAL (
			SELECT s.id FROM source_items si JOIN sources s ON s.id = si.source_id
			WHERE si.file_id = f.id AND s.user_id = $2
			ORDER BY (si.status = 'available') DESC, (s.access_mode = 'public') DESC LIMIT 1
		) src ON true
		ON CONFLICT (album_id, file_id) DO NOTHING`, id, userID, fileIDs)
	if err != nil {
		return 0, err
	}
	if _, err := s.pool.Exec(ctx, `UPDATE albums SET updated_at = now() WHERE id = $1`, id); err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

func (s *Service) RemoveItems(ctx context.Context, userID, id string, fileIDs []string) error {
	if len(fileIDs) > maxBulk {
		return ErrTooMany
	}
	if _, err := s.Get(ctx, userID, id); err != nil {
		return err
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM album_items WHERE album_id = $1 AND file_id = ANY($2::uuid[])`, id, fileIDs); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE albums SET updated_at = now(),
		       cover_file_id = CASE WHEN cover_file_id = ANY($2::uuid[]) THEN NULL ELSE cover_file_id END
		WHERE id = $1`, id, fileIDs)
	return err
}

var ErrBadOrder = errors.New("the order must list every photo in the album exactly once")

// SetOrder saves a custom arrangement (every photo, exactly once) and switches the album
// to custom order.
func (s *Service) SetOrder(ctx context.Context, userID, id string, fileIDs []string) error {
	if len(fileIDs) > maxBulk*4 {
		return ErrTooMany
	}
	if _, err := s.Get(ctx, userID, id); err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// Positions = index in the list. The list must match the album exactly, so a stale
	// tab (photos added/removed meanwhile) can't scramble it.
	tag, err := tx.Exec(ctx, `
		UPDATE album_items ai SET position = v.ord
		FROM unnest($2::uuid[]) WITH ORDINALITY AS v(file_id, ord)
		WHERE ai.album_id = $1 AND ai.file_id = v.file_id`, id, fileIDs)
	if err != nil {
		return err
	}
	var total int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM album_items WHERE album_id = $1`, id).Scan(&total); err != nil {
		return err
	}
	if int(tag.RowsAffected()) != total || len(fileIDs) != total {
		return ErrBadOrder
	}
	if _, err := tx.Exec(ctx, `UPDATE albums SET sort_mode = 'custom', updated_at = now() WHERE id = $1`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// SetSortMode switches between date order and the saved custom order.
func (s *Service) SetSortMode(ctx context.Context, userID, id, mode string) error {
	if mode != "date" && mode != "custom" {
		return errors.New(`sort mode must be "date" or "custom"`)
	}
	tag, err := s.pool.Exec(ctx, `UPDATE albums SET sort_mode = $3, updated_at = now() WHERE id = $1 AND user_id = $2`, id, userID, mode)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) SetCover(ctx context.Context, userID, id, fileID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE albums SET cover_file_id = $3, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND EXISTS (SELECT 1 FROM album_items WHERE album_id = $1 AND file_id = $3)`,
		id, userID, fileID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotInAlbum
	}
	return nil
}

// Items lists an album's photos in capture order. favoritesOf may be "" (public viewers).
func (s *Service) Items(ctx context.Context, albumID, favoritesOf string) ([]sources.Item, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT df.id, df.name, df.mime_type, df.width, df.height, df.taken_at, df.taken_at_source,
		       df.duration_ms, df.thumb_status, df.blurhash, fav.file_id IS NOT NULL,
		       -- gone from Drive: seen missing by a refresh, and not available in any of the owner's folders
		       (EXISTS (SELECT 1 FROM source_items si JOIN sources s ON s.id = si.source_id
		                WHERE si.file_id = df.id AND s.user_id = a.user_id AND si.status = 'missing')
		        AND NOT EXISTS (SELECT 1 FROM source_items si JOIN sources s ON s.id = si.source_id
		                WHERE si.file_id = df.id AND s.user_id = a.user_id AND si.status = 'available'))
		FROM album_items ai
		JOIN albums a ON a.id = ai.album_id
		JOIN drive_files df ON df.id = ai.file_id
		LEFT JOIN favorites fav ON fav.file_id = df.id AND fav.user_id = NULLIF($2, '')::uuid
		WHERE ai.album_id = $1
		ORDER BY CASE WHEN a.sort_mode = 'custom' THEN ai.position END,
		         COALESCE(df.taken_at, 'epoch'::timestamptz), ai.position`, albumID, favoritesOf)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (sources.Item, error) {
		it := sources.Item{DupCount: 1}
		err := r.Scan(&it.ID, &it.Name, &it.MimeType, &it.Width, &it.Height, &it.TakenAt, &it.DateSource,
			&it.DurationMs, &it.ThumbStatus, &it.BlurHash, &it.Favorite, &it.Unavailable)
		return it, err
	})
}

// ---------- share links ----------

type Share struct {
	ID            string     `json:"id"`
	Token         string     `json:"token"`
	AllowDownload bool       `json:"allowDownload"`
	ExpiresAt     *time.Time `json:"expiresAt"`
	RevokedAt     *time.Time `json:"revokedAt"`
	ViewCount     int64      `json:"viewCount"`
	CreatedAt     time.Time  `json:"createdAt"`
	Active        bool       `json:"active"`
}

const shareCols = `id, token, allow_download, expires_at, revoked_at, view_count, created_at,
	(revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now()))`

func scanShare(r pgx.Row) (*Share, error) {
	var sh Share
	err := r.Scan(&sh.ID, &sh.Token, &sh.AllowDownload, &sh.ExpiresAt, &sh.RevokedAt, &sh.ViewCount, &sh.CreatedAt, &sh.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &sh, err
}

func (s *Service) Shares(ctx context.Context, userID, albumID string) ([]*Share, error) {
	if _, err := s.Get(ctx, userID, albumID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT `+shareCols+` FROM share_links WHERE album_id = $1 ORDER BY created_at DESC`, albumID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Share{}
	for rows.Next() {
		sh, err := scanShare(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sh)
	}
	return out, rows.Err()
}

// CreateShare makes a new unguessable link (128 random bits).
func (s *Service) CreateShare(ctx context.Context, userID, albumID string, allowDownload bool, expiresAt *time.Time) (*Share, error) {
	if _, err := s.Get(ctx, userID, albumID); err != nil {
		return nil, err
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return scanShare(s.pool.QueryRow(ctx, `
		INSERT INTO share_links (token, album_id, allow_download, expires_at) VALUES ($1, $2, $3, $4)
		RETURNING `+shareCols, base64.RawURLEncoding.EncodeToString(b), albumID, allowDownload, expiresAt))
}

// ShareWithAlbum is a link plus the album it opens (for the "Shared links" page).
type ShareWithAlbum struct {
	Share
	AlbumID     string  `json:"albumId"`
	AlbumTitle  string  `json:"albumTitle"`
	AlbumCover  *string `json:"albumCoverFileId"`
	AlbumPhotos int     `json:"albumPhotos"`
}

// AllShares lists every link the user created, newest first. activeOnly hides
// expired and turned-off links.
func (s *Service) AllShares(ctx context.Context, userID string, activeOnly bool) ([]ShareWithAlbum, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT sl.id, sl.token, sl.allow_download, sl.expires_at, sl.revoked_at, sl.view_count, sl.created_at,
		       (sl.revoked_at IS NULL AND (sl.expires_at IS NULL OR sl.expires_at > now())) AS active,
		       a.id, a.title,
		       COALESCE(a.cover_file_id, (SELECT ai.file_id FROM album_items ai JOIN drive_files df ON df.id = ai.file_id
		                                  WHERE ai.album_id = a.id ORDER BY df.taken_at NULLS LAST, ai.position LIMIT 1)),
		       (SELECT count(*) FROM album_items ai WHERE ai.album_id = a.id)
		FROM share_links sl JOIN albums a ON a.id = sl.album_id
		WHERE a.user_id = $1
		  AND (NOT $2 OR (sl.revoked_at IS NULL AND (sl.expires_at IS NULL OR sl.expires_at > now())))
		ORDER BY active DESC, sl.created_at DESC
		LIMIT 500`, userID, activeOnly)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ShareWithAlbum, error) {
		var x ShareWithAlbum
		err := r.Scan(&x.ID, &x.Token, &x.AllowDownload, &x.ExpiresAt, &x.RevokedAt, &x.ViewCount, &x.CreatedAt,
			&x.Active, &x.AlbumID, &x.AlbumTitle, &x.AlbumCover, &x.AlbumPhotos)
		return x, err
	})
}

// RevokeShare turns a link off immediately (kept for the view history).
func (s *Service) RevokeShare(ctx context.Context, userID, shareID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE share_links sl SET revoked_at = now()
		FROM albums a WHERE sl.id = $1 AND a.id = sl.album_id AND a.user_id = $2 AND sl.revoked_at IS NULL`,
		shareID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Public is what an anonymous viewer of a share link may know.
type Public struct {
	AlbumID       string `json:"-"`
	OwnerID       string `json:"-"`
	Title         string `json:"title"`
	OwnerName     string `json:"ownerName"`
	AllowDownload bool   `json:"allowDownload"`
	SortMode      string `json:"sortMode"`
}

// ResolveShare validates a token and returns the album it opens.
func (s *Service) ResolveShare(ctx context.Context, token string) (*Public, error) {
	var p Public
	err := s.pool.QueryRow(ctx, `
		SELECT a.id, a.user_id, a.title, split_part(u.name, ' ', 1), sl.allow_download, a.sort_mode
		FROM share_links sl JOIN albums a ON a.id = sl.album_id JOIN users u ON u.id = a.user_id
		WHERE sl.token = $1 AND sl.revoked_at IS NULL AND (sl.expires_at IS NULL OR sl.expires_at > now())`,
		token).Scan(&p.AlbumID, &p.OwnerID, &p.Title, &p.OwnerName, &p.AllowDownload, &p.SortMode)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrShareGone
	}
	return &p, err
}

func (s *Service) CountView(ctx context.Context, token string) {
	_, _ = s.pool.Exec(ctx, `UPDATE share_links SET view_count = view_count + 1 WHERE token = $1`, token)
}

// UpdateShare changes download permission and/or expiry on a link the user owns.
// setExpiry=false leaves the expiry unchanged; expiresAt=nil with setExpiry=true means "never".
func (s *Service) UpdateShare(ctx context.Context, userID, shareID string, allowDownload *bool, setExpiry bool, expiresAt *time.Time) (*Share, error) {
	return scanShare(s.pool.QueryRow(ctx, `
		UPDATE share_links
		SET allow_download = COALESCE($3, allow_download),
		    expires_at = CASE WHEN $4 THEN $5 ELSE expires_at END
		WHERE id = $1 AND album_id IN (SELECT id FROM albums WHERE user_id = $2)
		RETURNING `+shareCols, shareID, userID, allowDownload, setExpiry, expiresAt))
}
