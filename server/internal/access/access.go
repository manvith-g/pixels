// Package access decides which Drive credential can read a folder: the app's API key for
// "anyone with the link" folders, or the folder owner's own Google access for private ones.
package access

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/oauth2"

	"pixels/server/internal/auth"
	"pixels/server/internal/drive"
)

type Resolver struct {
	pool   *pgxpool.Pool
	public *drive.Client
	auth   *auth.Service

	mu      sync.Mutex
	clients map[string]userClient
}

type userClient struct {
	ts     oauth2.TokenSource
	client *drive.Client
}

func New(pool *pgxpool.Pool, public *drive.Client, authSvc *auth.Service) *Resolver {
	return &Resolver{pool: pool, public: public, auth: authSvc, clients: map[string]userClient{}}
}

// Public is the API-key client for publicly shared folders.
func (r *Resolver) Public() *drive.Client { return r.public }

// ForUser returns a client acting as the user. Wraps drive.ErrNoAccess (and
// auth.ErrNoDriveAccess) when the user hasn't granted Drive access.
func (r *Resolver) ForUser(ctx context.Context, userID string) (*drive.Client, error) {
	ts, err := r.auth.DriveTokenSource(ctx, userID)
	if errors.Is(err, auth.ErrNoDriveAccess) {
		return nil, fmt.Errorf("%w: %w", drive.ErrNoAccess, err)
	}
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if c, ok := r.clients[userID]; ok && c.ts == ts {
		return c.client, nil
	}
	client, err := drive.NewWithToken(context.Background(), ts)
	if err != nil {
		return nil, err
	}
	r.clients[userID] = userClient{ts: ts, client: client}
	return client, nil
}

// ForSource returns the client that can read a saved folder.
func (r *Resolver) ForSource(ctx context.Context, sourceID string) (*drive.Client, error) {
	var mode, userID string
	err := r.pool.QueryRow(ctx, `SELECT access_mode, user_id FROM sources WHERE id = $1`, sourceID).Scan(&mode, &userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("%w: folder was removed", drive.ErrNoAccess)
	}
	if err != nil {
		return nil, err
	}
	if mode == "oauth" {
		return r.ForUser(ctx, userID)
	}
	return r.public, nil
}
