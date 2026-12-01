package sources

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Item is one photo/video as the gallery sees it, including this user's state.
type Item struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	MimeType    string     `json:"mimeType"`
	Width       *int       `json:"width"`
	Height      *int       `json:"height"`
	TakenAt     *time.Time `json:"takenAt"`
	DateSource  string     `json:"dateSource"`
	DurationMs  *int64     `json:"durationMs"`
	Folder      string     `json:"folder"`
	ThumbStatus string     `json:"thumbStatus"`
	BlurHash    *string    `json:"blurhash"`
	MomentID    *string    `json:"momentId"`
	Favorite    bool       `json:"favorite"`
	Hidden      bool       `json:"hidden"`
	IsClutter   bool       `json:"isClutter"`
	DupCount    int        `json:"dupCount"`              // photos in its duplicate group (1 = unique)
	IsDupExtra  bool       `json:"isDuplicate"`           // a non-primary copy
	Unavailable bool       `json:"unavailable,omitempty"` // albums: removed from Drive
}

type ItemPage struct {
	Items      []Item `json:"items"`
	NextCursor string `json:"nextCursor,omitempty"`
}

// ItemFilter narrows the gallery. Zero value = the default view: no hidden photos, no
// screenshots, one copy per duplicate group.
type ItemFilter struct {
	Folder         string // subfolder path; includes its subfolders. "" = all
	Type           string // "photo" | "video" | ""
	FavoritesOnly  bool
	ShowDuplicates bool
	ShowClutter    bool
	ShowHidden     bool
}

const itemSelect = `
	SELECT df.id, df.name, df.mime_type, df.width, df.height, df.taken_at, df.taken_at_source,
	       df.duration_ms, COALESCE(sf.path, ''), df.thumb_status, df.blurhash, si.moment_id,
	       fav.file_id IS NOT NULL, si.hidden, df.is_clutter, si.dup_count, NOT si.is_dup_primary,
	       COALESCE(df.taken_at, 'epoch'::timestamptz)
	FROM source_items si
	JOIN drive_files df ON df.id = si.file_id
	LEFT JOIN source_folders sf ON sf.id = si.folder_id
	LEFT JOIN favorites fav ON fav.file_id = df.id AND fav.user_id = @user`

const itemWhere = `
	WHERE si.source_id = @source AND si.status = 'available'
	  AND (@folder = '' OR sf.path = @folder OR sf.path LIKE @folder || '/%')
	  AND (@type = '' OR (@type = 'photo' AND df.mime_type LIKE 'image/%') OR (@type = 'video' AND df.mime_type LIKE 'video/%'))
	  AND (NOT @favs OR fav.file_id IS NOT NULL)
	  AND (@dups OR si.is_dup_primary)
	  AND (@clutter OR NOT df.is_clutter)
	  AND (@hidden OR NOT si.hidden)`

func filterArgs(userID, sourceID string, f ItemFilter) pgx.NamedArgs {
	return pgx.NamedArgs{
		"user": userID, "source": sourceID, "folder": f.Folder, "type": f.Type,
		"favs": f.FavoritesOnly, "dups": f.ShowDuplicates, "clutter": f.ShowClutter, "hidden": f.ShowHidden,
	}
}

func scanItem(r pgx.Row, sortKey *time.Time) (Item, error) {
	var it Item
	err := r.Scan(&it.ID, &it.Name, &it.MimeType, &it.Width, &it.Height, &it.TakenAt, &it.DateSource,
		&it.DurationMs, &it.Folder, &it.ThumbStatus, &it.BlurHash, &it.MomentID,
		&it.Favorite, &it.Hidden, &it.IsClutter, &it.DupCount, &it.IsDupExtra, sortKey)
	return it, err
}

// Items lists a folder's photos in capture order, keyset-paginated.
func (s *Service) Items(ctx context.Context, userID, id string, f ItemFilter, cursor string, limit int) (*ItemPage, error) {
	if _, err := s.Get(ctx, userID, id); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	args := filterArgs(userID, id, f)
	args["limit"] = limit + 1
	args["after_t"], args["after_id"] = (*time.Time)(nil), (*string)(nil)
	if cursor != "" {
		t, cid, err := decodeCursor(cursor)
		if err != nil {
			return nil, err
		}
		args["after_t"], args["after_id"] = t, cid
	}
	rows, err := s.pool.Query(ctx, itemSelect+itemWhere+`
		  AND (@after_t::timestamptz IS NULL OR (COALESCE(df.taken_at, 'epoch'::timestamptz), df.id) > (@after_t, @after_id::uuid))
		ORDER BY COALESCE(df.taken_at, 'epoch'::timestamptz), df.id
		LIMIT @limit`, args)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	page := &ItemPage{Items: []Item{}}
	var lastSort time.Time
	for rows.Next() {
		var sortKey time.Time
		it, err := scanItem(rows, &sortKey)
		if err != nil {
			return nil, err
		}
		if len(page.Items) == limit {
			page.NextCursor = encodeCursor(lastSort, page.Items[len(page.Items)-1].ID)
			break
		}
		page.Items = append(page.Items, it)
		lastSort = sortKey
	}
	return page, rows.Err()
}

// ---------- stats & folders (for the filter bar) ----------

type Stats struct {
	Visible    int `json:"visible"`    // in the default view
	Favorites  int `json:"favorites"`  //
	Videos     int `json:"videos"`     //
	Duplicates int `json:"duplicates"` // extra copies hidden by default
	Clutter    int `json:"clutter"`    // screenshots hidden by default
	Hidden     int `json:"hidden"`     // hidden by the user
}

func (s *Service) Stats(ctx context.Context, userID, id string) (*Stats, error) {
	if _, err := s.Get(ctx, userID, id); err != nil {
		return nil, err
	}
	var st Stats
	err := s.pool.QueryRow(ctx, `
		SELECT
			count(*) FILTER (WHERE si.is_dup_primary AND NOT df.is_clutter AND NOT si.hidden),
			count(*) FILTER (WHERE fav.file_id IS NOT NULL),
			count(*) FILTER (WHERE df.mime_type LIKE 'video/%' AND si.is_dup_primary AND NOT si.hidden),
			count(*) FILTER (WHERE NOT si.is_dup_primary),
			count(*) FILTER (WHERE df.is_clutter AND si.is_dup_primary),
			count(*) FILTER (WHERE si.hidden)
		FROM source_items si
		JOIN drive_files df ON df.id = si.file_id
		LEFT JOIN favorites fav ON fav.file_id = df.id AND fav.user_id = $2
		WHERE si.source_id = $1 AND si.status = 'available'`, id, userID,
	).Scan(&st.Visible, &st.Favorites, &st.Videos, &st.Duplicates, &st.Clutter, &st.Hidden)
	return &st, err
}

type FolderCount struct {
	Path  string `json:"path"`
	Count int    `json:"count"`
}

// Folders lists subfolders that contain photos (often "whose phone").
func (s *Service) Folders(ctx context.Context, userID, id string) ([]FolderCount, error) {
	if _, err := s.Get(ctx, userID, id); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT sf.path, count(*) FROM source_items si JOIN source_folders sf ON sf.id = si.folder_id
		WHERE si.source_id = $1 AND si.status = 'available' AND sf.path <> ''
		GROUP BY sf.path ORDER BY sf.path`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (FolderCount, error) {
		var f FolderCount
		err := r.Scan(&f.Path, &f.Count)
		return f, err
	})
}

// ---------- user actions ----------

var ErrTooMany = errors.New("too many photos in one request")

const maxBulk = 5000

// SetFavorite (un)favorites photos the user can see. Favorites belong to the user, so a
// photo favorited in one folder is a favorite everywhere it appears.
func (s *Service) SetFavorite(ctx context.Context, userID string, fileIDs []string, on bool) error {
	if len(fileIDs) > maxBulk {
		return ErrTooMany
	}
	if on {
		_, err := s.pool.Exec(ctx, `
			INSERT INTO favorites (user_id, file_id)
			SELECT $1, f FROM unnest($2::uuid[]) AS f
			WHERE EXISTS (SELECT 1 FROM source_items si JOIN sources src ON src.id = si.source_id
			              WHERE si.file_id = f AND src.user_id = $1)
			ON CONFLICT DO NOTHING`, userID, fileIDs)
		return err
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM favorites WHERE user_id = $1 AND file_id = ANY($2::uuid[])`, userID, fileIDs)
	return err
}

// SetHidden hides/unhides photos within one of the user's folders (Drive is untouched).
func (s *Service) SetHidden(ctx context.Context, userID, sourceID string, fileIDs []string, hidden bool) error {
	if len(fileIDs) > maxBulk {
		return ErrTooMany
	}
	if _, err := s.Get(ctx, userID, sourceID); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE source_items SET hidden = $3 WHERE source_id = $1 AND file_id = ANY($2::uuid[])`,
		sourceID, fileIDs, hidden)
	return err
}
