package auth

import (
	"context"
	"crypto/sha256"
	"errors"
	"slices"
	"sync"

	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"
)

// ErrNoDriveAccess means the user hasn't granted read-only Drive access (or never signed in).
var ErrNoDriveAccess = errors.New("user has not granted Google Drive access")

type cachedTokenSource struct {
	tokenHash [32]byte
	ts        oauth2.TokenSource
}

var (
	tsMu    sync.Mutex
	tsCache = map[string]cachedTokenSource{}
)

// DriveTokenSource returns an auto-refreshing token source that acts as the user for
// read-only Drive calls. Access tokens are cached in memory and refreshed as needed;
// only the encrypted refresh token is stored in the database.
func (s *Service) DriveTokenSource(ctx context.Context, userID string) (oauth2.TokenSource, error) {
	var sealed []byte
	var scopes []string
	err := s.pool.QueryRow(ctx,
		`SELECT refresh_token_enc, scopes FROM google_credentials WHERE user_id = $1`, userID).Scan(&sealed, &scopes)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (sealed == nil || !slices.Contains(scopes, DriveScope))) {
		return nil, ErrNoDriveAccess
	}
	if err != nil {
		return nil, err
	}
	refresh, err := s.sealer.Open(sealed)
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256(refresh)

	tsMu.Lock()
	defer tsMu.Unlock()
	if c, ok := tsCache[userID]; ok && c.tokenHash == hash {
		return c.ts, nil
	}
	// Background context: the token source outlives this request (used by workers too).
	ts := oauth2.ReuseTokenSource(nil, s.oauth.TokenSource(context.Background(), &oauth2.Token{RefreshToken: string(refresh)}))
	tsCache[userID] = cachedTokenSource{tokenHash: hash, ts: ts}
	return ts, nil
}
