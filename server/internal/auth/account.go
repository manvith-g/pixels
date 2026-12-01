package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// revokeAtGoogle tells Google to invalidate the token (and every grant tied to it).
// Best effort: we forget the token either way.
func revokeAtGoogle(ctx context.Context, token string) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://oauth2.googleapis.com/revoke",
		strings.NewReader(url.Values{"token": {token}}.Encode()))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		slog.Warn("revoke google token", "err", err)
		return
	}
	resp.Body.Close()
}

func (s *Service) storedRefreshToken(ctx context.Context, userID string) (string, error) {
	var sealed []byte
	err := s.pool.QueryRow(ctx, `SELECT refresh_token_enc FROM google_credentials WHERE user_id = $1`, userID).Scan(&sealed)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && sealed == nil) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	plain, err := s.sealer.Open(sealed)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func forgetCachedToken(userID string) {
	tsMu.Lock()
	delete(tsCache, userID)
	tsMu.Unlock()
}

// DisconnectDrive revokes our Drive access at Google and deletes the stored token.
// Private folders stop updating (marked no_access); public folders keep working.
// The user stays signed in.
func (s *Service) DisconnectDrive(ctx context.Context, userID string) error {
	token, err := s.storedRefreshToken(ctx, userID)
	if err != nil {
		return err
	}
	if token != "" {
		revokeAtGoogle(ctx, token)
	}
	forgetCachedToken(userID)
	if _, err := s.pool.Exec(ctx, `
		UPDATE google_credentials SET refresh_token_enc = NULL, scopes = array_remove(scopes, $2), updated_at = now()
		WHERE user_id = $1`, userID, DriveScope); err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `UPDATE sources SET status = 'no_access' WHERE user_id = $1 AND access_mode = 'oauth'`, userID)
	return err
}

// DeleteAccount permanently removes the user and everything tied to them: folders,
// albums, share links, favorites, sessions and Google credentials (cascading deletes).
// Thumbnails no other user needs are removed afterwards by the GC job.
func (s *Service) DeleteAccount(ctx context.Context, w http.ResponseWriter, userID string) error {
	token, err := s.storedRefreshToken(ctx, userID)
	if err != nil {
		slog.Warn("delete account: read token", "err", err) // still delete the account
	}
	if token != "" {
		revokeAtGoogle(ctx, token)
	}
	forgetCachedToken(userID)
	if _, err := s.pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID); err != nil {
		return err
	}
	s.setCookie(w, SessionCookie, "", -1)
	return nil
}
