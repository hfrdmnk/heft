package feature_test

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/bluesky-social/indigo/atproto/atcrypto"
	"github.com/bluesky-social/indigo/atproto/auth/oauth"
	"github.com/bluesky-social/indigo/atproto/syntax"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/atproto"
	"app/database/factories"
	"app/tests"
)

func TestGuestsGetA401FromTheCurrentUserEndpoint(t *testing.T) {
	client := tests.New(t)

	client.GetJSON("/api/user").AssertUnauthorized()
}

func TestTheCurrentUserEndpointReturnsTheLoggedInUser(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).GetJSON("/api/user").
		AssertOK().
		AssertJSON(map[string]any{"did": user.DID, "handle": user.Handle})
}

func TestLoggingOutDeletesTheOAuthSessionAndEndsTheLogin(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	other := client.Create(factories.User)
	saveOAuthSession(t, client.Context(), user.DID, "this-login")
	saveOAuthSession(t, client.Context(), user.DID, "another-device")
	saveOAuthSession(t, client.Context(), other.DID, "this-login")

	client.ActingAs(&user).
		WithSession(map[string]any{atproto.SessionKey: "this-login"}).
		DeleteJSON("/api/session").
		AssertNoContent().
		AssertSessionMissing(atproto.SessionKey).
		AssertGuest()

	client.AssertDatabaseMissing("oauth_sessions", db.Values{"did": user.DID, "session_id": "this-login"})
	client.AssertDatabaseHas("oauth_sessions", db.Values{"did": user.DID, "session_id": "another-device"})
	client.AssertDatabaseHas("oauth_sessions", db.Values{"did": other.DID, "session_id": "this-login"})
	client.GetJSON("/api/user").AssertUnauthorized()
}

func TestLoginsOutlastAClosedBrowserForHalfAYear(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"SESSION_LIFETIME":        "",
		"SESSION_EXPIRE_ON_CLOSE": "",
	}))

	response := client.GetJSON("/api/user")

	for _, cookie := range (&http.Response{Header: response.Header}).Cookies() {
		if strings.HasSuffix(cookie.Name, "_session") {
			if want := 180 * 24 * 60 * 60; cookie.MaxAge != want {
				t.Errorf("session cookie Max-Age = %d, want %d", cookie.MaxAge, want)
			}

			return
		}
	}
	t.Error("the response set no session cookie")
}

func TestLoggingInCreatesTheLogSpaceAndTheUser(t *testing.T) {
	client := tests.New(t)
	pds := newFakePDS(t, did)
	state := pds.startLogin(client)

	client.WithSession(map[string]any{"atproto_oauth_state": state}).
		Get("/oauth/callback?"+url.Values{"state": {state}, "iss": {pds.url}, "code": {"code"}}.Encode()).
		AssertRedirect("/").
		AssertSessionHas(atproto.SessionKey, state)

	client.AssertDatabaseHas("users", db.Values{"did": did, "handle": "lifter.example"})
	client.AssertDatabaseHas("oauth_sessions", db.Values{"did": did, "session_id": state})
	if !slices.Contains(pds.spaces, pds.space()) {
		t.Errorf("spaces = %v, want the workout log space", pds.spaces)
	}
	client.GetJSON("/api/user").AssertOK().AssertJSON(map[string]any{"did": did, "handle": "lifter.example"})
}

func TestAccountsOnServersWithoutPrivateSpacesCantLogIn(t *testing.T) {
	client := tests.New(t)
	pds := newFakePDS(t, did)
	pds.noSpaces = true
	state := pds.startLogin(client)

	client.WithSession(map[string]any{"atproto_oauth_state": state}).
		Get("/oauth/callback?" + url.Values{"state": {state}, "iss": {pds.url}, "code": {"code"}}.Encode()).
		AssertForbidden().
		AssertSeeText("Your server doesn't support private spaces yet").
		AssertGuest()

	client.AssertDatabaseMissing("users", db.Values{"did": did})
	client.AssertDatabaseMissing("oauth_sessions", db.Values{"did": did})
	client.GetJSON("/api/user").AssertUnauthorized()
}

func TestHandlesThatCantResolveAreUnknownAccounts(t *testing.T) {
	client, _ := confidentialClient(t)

	for _, handle := range []string{"handle.invalid", "someone.invalid", "@lifter.local"} {
		client.GetJSON("/oauth/login?" + url.Values{"handle": {handle}}.Encode()).
			AssertUnprocessable().
			AssertInvalid("handle")
	}
}

func TestGuestsCantLogOut(t *testing.T) {
	client := tests.New(t)

	client.DeleteJSON("/api/session").AssertUnauthorized()
}

func saveOAuthSession(t *testing.T, ctx context.Context, did, sessionID string) {
	t.Helper()

	dpopKey, err := atcrypto.GeneratePrivateKeyP256()
	if err != nil {
		t.Fatal(err)
	}

	err = atproto.Store{}.SaveSession(ctx, oauth.ClientSessionData{
		AccountDID:              syntax.DID(did),
		SessionID:               sessionID,
		HostURL:                 "https://pds.example",
		AuthServerURL:           "https://pds.example",
		AccessToken:             "access",
		RefreshToken:            "refresh",
		DPoPPrivateKeyMultibase: dpopKey.Multibase(),
	})
	if err != nil {
		t.Fatal(err)
	}
}
