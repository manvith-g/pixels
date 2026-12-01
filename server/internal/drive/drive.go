// Package drive wraps the Google Drive v3 API for read-only listing.
// Public folders use the API key; private folders (M5) use the user's OAuth token.
package drive

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"regexp"
	"strings"
	"time"

	"golang.org/x/oauth2"
	gdrive "google.golang.org/api/drive/v3"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
)

const FolderMime = "application/vnd.google-apps.folder"

// plainHTTP fetches thumbnail links without credentials.
var plainHTTP = &http.Client{Timeout: 60 * time.Second}

// ErrNoAccess means the folder doesn't exist or this credential can't see it.
var ErrNoAccess = errors.New("no access to this Drive item")

// fileFields lists exactly what we store (smaller responses = faster listing).
const fileFields = "id,name,mimeType,size,md5Checksum,createdTime,modifiedTime,resourceKey," +
	"owners(displayName),thumbnailLink," +
	"imageMediaMetadata(width,height,rotation,time,cameraMake,cameraModel,location)," +
	"videoMediaMetadata(width,height,durationMillis)"

type Client struct {
	svc  *gdrive.Service
	http *http.Client // for fetching thumbnail links (authenticated in token mode)
}

// NewWithAPIKey is for folders shared as "anyone with the link".
func NewWithAPIKey(ctx context.Context, key string) (*Client, error) {
	if key == "" {
		return nil, errors.New("GOOGLE_API_KEY is not set")
	}
	svc, err := gdrive.NewService(ctx, option.WithAPIKey(key))
	if err != nil {
		return nil, err
	}
	return &Client{svc: svc, http: plainHTTP}, nil
}

// NewWithToken is for private folders, acting as the signed-in user.
func NewWithToken(ctx context.Context, ts oauth2.TokenSource) (*Client, error) {
	hc := oauth2.NewClient(ctx, ts)
	hc.Timeout = 60 * time.Second
	svc, err := gdrive.NewService(ctx, option.WithHTTPClient(hc))
	if err != nil {
		return nil, err
	}
	return &Client{svc: svc, http: hc}, nil
}

// Folder is basic info about a folder.
type Folder struct {
	ID   string
	Name string
}

// GetFolder checks the ID is a folder this client can read.
func (c *Client) GetFolder(ctx context.Context, id, resourceKey string) (*Folder, error) {
	var f *gdrive.File
	err := retry(ctx, func() error {
		call := c.svc.Files.Get(id).Fields("id,name,mimeType").SupportsAllDrives(true).Context(ctx)
		setResourceKey(call.Header(), id, resourceKey)
		var err error
		f, err = call.Do()
		return err
	})
	if err != nil {
		return nil, mapErr(err)
	}
	if f.MimeType != FolderMime {
		return nil, fmt.Errorf("%w: item is not a folder", ErrNoAccess)
	}
	return &Folder{ID: f.Id, Name: f.Name}, nil
}

// Page is one page of a folder's children.
type Page struct {
	Files         []*gdrive.File
	NextPageToken string
}

// ListChildren returns one page (up to 1000 items) of a folder's direct children.
func (c *Client) ListChildren(ctx context.Context, folderID, resourceKey, pageToken string) (*Page, error) {
	var res *gdrive.FileList
	err := retry(ctx, func() error {
		call := c.svc.Files.List().
			Q(fmt.Sprintf("'%s' in parents and trashed = false", escapeQ(folderID))).
			Fields(googleapi.Field("nextPageToken,files(" + fileFields + ")")).
			PageSize(1000).
			SupportsAllDrives(true).
			IncludeItemsFromAllDrives(true).
			Context(ctx)
		if pageToken != "" {
			call = call.PageToken(pageToken)
		}
		setResourceKey(call.Header(), folderID, resourceKey)
		var err error
		res, err = call.Do()
		return err
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &Page{Files: res.Files, NextPageToken: res.NextPageToken}, nil
}

var thumbSizeRe = regexp.MustCompile(`=s\d+(-[a-z0-9-]+)?$`)

// ErrNoThumbnail means Drive has no preview image for this file (yet).
var ErrNoThumbnail = errors.New("drive has no thumbnail for this file")

// FetchThumbnail downloads Drive's own preview image for a file at roughly `size` px on
// the long edge. Drive renders previews for HEIC, RAW and videos, so we never decode those.
func (c *Client) FetchThumbnail(ctx context.Context, fileID, resourceKey string, size int) (io.ReadCloser, error) {
	var f *gdrive.File
	err := retry(ctx, func() error {
		call := c.svc.Files.Get(fileID).Fields("thumbnailLink,hasThumbnail").SupportsAllDrives(true).Context(ctx)
		setResourceKey(call.Header(), fileID, resourceKey)
		var err error
		f, err = call.Do()
		return err
	})
	if err != nil {
		return nil, mapErr(err)
	}
	if f.ThumbnailLink == "" {
		return nil, ErrNoThumbnail
	}
	link := f.ThumbnailLink
	if thumbSizeRe.MatchString(link) {
		link = thumbSizeRe.ReplaceAllString(link, fmt.Sprintf("=s%d", size))
	} else {
		link += fmt.Sprintf("=s%d", size)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err == nil && resp.StatusCode != http.StatusOK && c.http != plainHTTP {
		// Thumbnail links are short-lived signed URLs; some reject an Authorization
		// header. Retry without credentials.
		resp.Body.Close()
		resp, err = plainHTTP.Do(req.Clone(ctx))
	}
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("thumbnail fetch: status %d", resp.StatusCode)
	}
	return resp.Body, nil
}

// Download streams the original file. rangeHeader (e.g. "bytes=0-") is passed through
// so videos can seek; the caller must close the response body.
func (c *Client) Download(ctx context.Context, fileID, resourceKey, rangeHeader string) (*http.Response, error) {
	call := c.svc.Files.Get(fileID).SupportsAllDrives(true).Context(ctx)
	setResourceKey(call.Header(), fileID, resourceKey)
	if rangeHeader != "" {
		call.Header().Set("Range", rangeHeader)
	}
	resp, err := call.Download()
	if err != nil {
		return nil, mapErr(err)
	}
	return resp, nil
}

// IsMedia reports whether a Drive item is a photo or video we show.
func IsMedia(mime string) bool {
	return strings.HasPrefix(mime, "image/") || strings.HasPrefix(mime, "video/")
}

// ---------- helpers ----------

func setResourceKey(h http.Header, id, key string) {
	if key != "" {
		h.Set("X-Goog-Drive-Resource-Keys", id+"/"+key)
	}
}

func escapeQ(s string) string { return strings.ReplaceAll(s, "'", `\'`) }

func mapErr(err error) error {
	var ge *googleapi.Error
	if errors.As(err, &ge) && (ge.Code == http.StatusNotFound || ge.Code == http.StatusForbidden && !isRateLimit(ge)) {
		return fmt.Errorf("%w: %s", ErrNoAccess, ge.Message)
	}
	// The user revoked our access in their Google account (or the refresh token expired).
	var re *oauth2.RetrieveError
	if errors.As(err, &re) {
		return fmt.Errorf("%w: Google access was revoked; sign in again", ErrNoAccess)
	}
	return err
}

func isRateLimit(ge *googleapi.Error) bool {
	if ge.Code == http.StatusTooManyRequests {
		return true
	}
	for _, e := range ge.Errors {
		if e.Reason == "rateLimitExceeded" || e.Reason == "userRateLimitExceeded" {
			return true
		}
	}
	return false
}

// retry retries rate limits and server errors with exponential backoff + jitter.
func retry(ctx context.Context, fn func() error) error {
	const attempts = 6
	delay := 500 * time.Millisecond
	var err error
	for i := 0; i < attempts; i++ {
		if err = fn(); err == nil {
			return nil
		}
		var ge *googleapi.Error
		retryable := errors.As(err, &ge) && (isRateLimit(ge) || ge.Code >= 500)
		if !retryable || i == attempts-1 {
			return err
		}
		sleep := delay + time.Duration(rand.Int64N(int64(delay)))
		select {
		case <-time.After(sleep):
		case <-ctx.Done():
			return ctx.Err()
		}
		delay *= 2
	}
	return err
}
