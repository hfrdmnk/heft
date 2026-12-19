package sessions

import (
	"log/slog"

	"github.com/bluesky-social/indigo/atproto/syntax"
	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/atproto"
	"app/models"
	"app/services"
)

func Destroy(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	if sessionID, ok := r.Session().Value[string](atproto.SessionKey); ok {
		// The OAuth session is deleted even when its server can't revoke the tokens, so logging out still works...
		err := services.From(r).ATProto.Logout(r, syntax.DID(user.DID), sessionID)
		if err != nil {
			slog.WarnContext(r, "revoking OAuth session failed", "did", user.DID, "err", err)
		}
	}

	if err := auth.LogoutCurrentDevice(r); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
