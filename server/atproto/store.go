package atproto

import (
	"context"
	"fmt"
	"time"

	"github.com/bluesky-social/indigo/atproto/auth/oauth"
	"github.com/bluesky-social/indigo/atproto/syntax"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

// Store keeps OAuth sessions and pending auth requests in the database,
// encrypted with the application key, since they hold tokens and DPoP keys.
type Store struct{}

var _ oauth.ClientAuthStore = Store{}

func (Store) GetSession(ctx context.Context, did syntax.DID, sessionID string) (*oauth.ClientSessionData, error) {
	data, err := sessions(did, sessionID).Value[crypt.Encrypted[oauth.ClientSessionData]](ctx, "data")
	if err != nil {
		return nil, fmt.Errorf("loading OAuth session for %s: %w", did, err)
	}

	return &data.Value, nil
}

func (Store) SaveSession(ctx context.Context, sess oauth.ClientSessionData) error {
	now := date.Now(ctx)

	_, err := db.Table("oauth_sessions").Upsert(ctx,
		[]db.Values{{
			"did":        sess.AccountDID.String(),
			"session_id": sess.SessionID,
			"data":       crypt.NewEncrypted(sess),
			"created_at": now,
			"updated_at": now,
		}},
		[]string{"did", "session_id"},
		[]string{"data", "updated_at"},
	)

	return err
}

func (Store) DeleteSession(ctx context.Context, did syntax.DID, sessionID string) error {
	_, err := sessions(did, sessionID).Delete(ctx)

	return err
}

func (Store) GetAuthRequestInfo(ctx context.Context, state string) (*oauth.AuthRequestData, error) {
	data, err := db.Table("oauth_auth_requests").
		WhereEq("state", state).
		Value[crypt.Encrypted[oauth.AuthRequestData]](ctx, "data")
	if err != nil {
		return nil, fmt.Errorf("loading OAuth auth request: %w", err)
	}

	return &data.Value, nil
}

func (Store) SaveAuthRequestInfo(ctx context.Context, info oauth.AuthRequestData) error {
	return db.Table("oauth_auth_requests").Insert(ctx, db.Values{
		"state":      info.State,
		"data":       crypt.NewEncrypted(info),
		"created_at": date.Now(ctx),
	})
}

func (Store) DeleteAuthRequestInfo(ctx context.Context, state string) error {
	_, err := db.Table("oauth_auth_requests").WhereEq("state", state).Delete(ctx)

	return err
}

// Prune deletes auth requests that nobody finished, OAuth sessions that went
// unused for longer than a confidential client's refresh token lives, and
// tombstones of records deleted that long ago.
func Prune(ctx context.Context) error {
	now := date.Now(ctx)

	_, err := db.Table("oauth_auth_requests").WhereLt("created_at", now.Add(-time.Hour)).Delete(ctx)
	if err != nil {
		return err
	}

	_, err = db.Table("oauth_sessions").WhereLt("updated_at", now.AddDate(0, 0, -180)).Delete(ctx)
	if err != nil {
		return err
	}

	_, err = db.Table("deleted_records").WhereLt("deleted_at", now.AddDate(0, 0, -180)).Delete(ctx)

	return err
}

func sessions(did syntax.DID, sessionID string) *db.Query {
	return db.Table("oauth_sessions").WhereEq("did", did.String()).WhereEq("session_id", sessionID)
}
