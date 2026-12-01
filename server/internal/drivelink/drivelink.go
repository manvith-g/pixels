// Package drivelink extracts a Google Drive folder ID (and resource key) from the many
// URL shapes people copy from Drive.
package drivelink

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

var (
	ErrInvalid  = errors.New("not a Google Drive folder link")
	ErrFileLink = errors.New("this is a link to a single file, not a folder")
)

// Folder is a parsed folder reference.
type Folder struct {
	ID          string
	ResourceKey string // only on some older shared links
}

var (
	idRe       = regexp.MustCompile(`^[A-Za-z0-9_-]{10,}$`)
	foldersRe  = regexp.MustCompile(`/folders/([A-Za-z0-9_-]{10,})`)
	fileLinkRe = regexp.MustCompile(`^/(file/d/|document/d/|spreadsheets/d/|presentation/d/)`)
)

// Parse accepts:
//
//	https://drive.google.com/drive/folders/<id>?usp=sharing
//	https://drive.google.com/drive/u/1/folders/<id>
//	https://drive.google.com/drive/mobile/folders/<id>
//	https://drive.google.com/open?id=<id>
//	https://drive.google.com/folderview?id=<id>
//	...?resourcekey=<key>
//	a bare folder ID
func Parse(raw string) (Folder, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Folder{}, ErrInvalid
	}
	if idRe.MatchString(raw) {
		return Folder{ID: raw}, nil
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return Folder{}, ErrInvalid
	}
	host := strings.ToLower(u.Hostname())
	if host != "drive.google.com" && host != "docs.google.com" {
		return Folder{}, ErrInvalid
	}
	q := u.Query()
	key := q.Get("resourcekey")

	if m := foldersRe.FindStringSubmatch(u.Path); m != nil {
		return Folder{ID: m[1], ResourceKey: key}, nil
	}
	if fileLinkRe.MatchString(u.Path) {
		return Folder{}, ErrFileLink
	}
	if u.Path == "/open" || u.Path == "/folderview" {
		if id := q.Get("id"); idRe.MatchString(id) {
			return Folder{ID: id, ResourceKey: key}, nil
		}
	}
	return Folder{}, ErrInvalid
}
