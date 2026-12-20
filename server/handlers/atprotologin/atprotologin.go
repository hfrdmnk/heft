package atprotologin

import (
	"errors"
	"log/slog"
	"net"
	"net/http"
	"slices"

	"github.com/bluesky-social/indigo/atproto/auth/oauth"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/atproto"
	"app/models"
	"app/services"
)

const stateKey = "atproto_oauth_state"

type Login struct {
	Handle string `json:"handle"`
}

func (f *Login) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Handle, rule.Required, rule.Max(2048)))
}

func Redirect(r *web.Request) *web.Response {
	form, err := r.Query[Login]()
	if err != nil {
		return web.Fail(err)
	}

	client := services.From(r).ATProto
	if client.Loopback() && r.Hostname() != "127.0.0.1" {
		return web.Redirect(onLoopbackIP(r))
	}

	redirectURL, state, err := client.StartLogin(r, form.Handle)
	if errors.Is(err, atproto.ErrUnknownAccount) {
		return web.Invalid("handle", "We couldn't find an atproto account for that handle.")
	}
	if errors.Is(err, atproto.ErrUnreachable) {
		slog.WarnContext(r, "login start couldn't reach a server", "handle", form.Handle, "err", err)

		return web.Abortf(http.StatusServiceUnavailable, "We couldn't reach the servers behind that account. Try again in a moment.")
	}
	if err != nil {
		return web.Fail(err)
	}

	// Tying the state to this browser stops anyone from finishing their own login in someone else's browser...
	r.Session().Put(stateKey, state)

	return web.Redirect(redirectURL)
}

func Callback(r *web.Request) *web.Response {
	client := services.From(r).ATProto

	state, _ := r.Session().Pull[string](stateKey)
	if state == "" || state != r.URL.Query().Get("state") {
		return web.Abortf(http.StatusBadRequest, "This login didn't start in this browser.")
	}

	session, err := client.ProcessCallback(r, r.URL.Query())
	if _, cancelled := errors.AsType[*oauth.AuthRequestCallbackError](err); cancelled {
		return web.Redirect("/")
	}
	if err != nil {
		return web.Fail(err)
	}

	if alpha := services.From(r).AlphaDIDs; alpha != nil && !slices.Contains(alpha, session.AccountDID) {
		if err := client.Logout(r, session.AccountDID, session.SessionID); err != nil {
			slog.WarnContext(r, "revoking OAuth session failed", "did", session.AccountDID, "err", err)
		}
		slog.InfoContext(r, "login refused: not in the alpha", "did", session.AccountDID)

		return web.Abortf(http.StatusForbidden, "Heft is in a closed alpha, and this account isn't invited yet. Heft keeps working in this browser without logging in.")
	}

	resumed, err := client.ResumeSession(r, session.AccountDID, session.SessionID)
	if err != nil {
		return web.Fail(err)
	}
	err = atproto.CreateLogSpace(r, resumed.APIClient())
	if errors.Is(err, atproto.ErrSpacesUnsupported) {
		if err := client.Logout(r, session.AccountDID, session.SessionID); err != nil {
			slog.WarnContext(r, "revoking OAuth session failed", "did", session.AccountDID, "err", err)
		}
		slog.InfoContext(r, "login refused: no private spaces", "did", session.AccountDID, "err", err)

		// A 403 is the error page that shows its message...
		return web.Abortf(http.StatusForbidden, "Your server doesn't support private spaces yet, so Heft can't keep your workout log there. Heft keeps working in this browser without logging in.")
	}
	if err != nil {
		return web.Fail(err)
	}

	account, err := client.Dir.LookupDID(r, session.AccountDID)
	if err != nil {
		return web.Fail(err)
	}

	user, _, err := model.UpdateOrCreate[models.User](r,
		db.Values{"did": session.AccountDID.String()},
		db.Values{"handle": account.Handle.String()},
	)
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.Login(r, &user, false); err != nil {
		return web.Fail(err)
	}
	r.Session().Put(atproto.SessionKey, session.SessionID)

	// Pruning on login rather than on a schedule leaves nothing to wake the app while it hibernates.
	if err := atproto.Prune(r); err != nil {
		slog.WarnContext(r, "pruning stale OAuth data failed", "err", err)
	}

	return web.Redirect("/")
}

// onLoopbackIP returns r's URL on 127.0.0.1, where atproto sends loopback
// logins back to, so the login starts with the session cookie it ends with.
func onLoopbackIP(r *web.Request) string {
	host := "127.0.0.1"
	if _, port, err := net.SplitHostPort(r.Host); err == nil {
		host = net.JoinHostPort(host, port)
	}

	return "http://" + host + r.URL.RequestURI()
}
