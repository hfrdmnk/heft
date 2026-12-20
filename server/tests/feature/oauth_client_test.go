package feature_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/bluesky-social/indigo/atproto/atcrypto"
	"github.com/bluesky-social/indigo/atproto/auth/oauth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/atproto"
	"app/tests"
)

func TestTheClientMetadataDescribesAConfidentialClient(t *testing.T) {
	client, _ := confidentialClient(t)

	response := client.GetJSON("/oauth/client-metadata.json").
		AssertOK().
		AssertJSON(map[string]any{
			"client_id":                       "https://heft.example/oauth/client-metadata.json",
			"application_type":                "web",
			"grant_types":                     []string{"authorization_code", "refresh_token"},
			"scope":                           atproto.Scope,
			"response_types":                  []string{"code"},
			"redirect_uris":                   []string{"https://heft.example/oauth/callback"},
			"token_endpoint_auth_method":      "private_key_jwt",
			"token_endpoint_auth_signing_alg": "ES256",
			"dpop_bound_access_tokens":        true,
			"jwks_uri":                        "https://heft.example/oauth/jwks.json",
			"client_name":                     "Heft",
		}).
		AssertJSONMissingPath("jwks")

	metadata := response.JSON[oauth.ClientMetadata]()
	if err := metadata.Validate("https://heft.example/oauth/client-metadata.json"); err != nil {
		t.Error(err)
	}
}

func TestTheJWKSHoldsOnlyThePublicSigningKey(t *testing.T) {
	client, key := confidentialClient(t)
	public, err := key.PublicKey()
	if err != nil {
		t.Fatal(err)
	}
	want, err := public.JWK()
	if err != nil {
		t.Fatal(err)
	}

	response := client.GetJSON("/oauth/jwks.json").
		AssertOK().
		AssertJSONCount("keys", 1).
		AssertJSONPath("keys.0.kty", "EC").
		AssertJSONPath("keys.0.crv", "P-256").
		AssertJSONPath("keys.0.x", want.X).
		AssertJSONPath("keys.0.y", want.Y).
		AssertJSONPathWhere("keys.0.kid", func(kid string) bool { return kid != "" }).
		AssertJSONMissingPath("keys.0.d")

	if strings.Contains(response.Body, key.Multibase()) {
		t.Error("the JWKS contains the private key")
	}
}

func TestTheLocalLoopbackClientHasNoHostedDocuments(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_URL": "http://localhost:8000"}))

	client.GetJSON("/oauth/client-metadata.json").AssertNotFound()
	client.GetJSON("/oauth/jwks.json").AssertNotFound()
}

func TestOAuthSessionsAreStoredEncrypted(t *testing.T) {
	client := tests.New(t)
	saveOAuthSession(t, client.Context(), "did:plc:abc", "session")

	stored, err := db.Table("oauth_sessions").WhereEq("did", "did:plc:abc").Value[string](client.Context(), "data")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, "refresh") || json.Valid([]byte(stored)) {
		t.Errorf("stored session data isn't encrypted: %s", stored)
	}

	session, err := atproto.Store{}.GetSession(client.Context(), "did:plc:abc", "session")
	if err != nil {
		t.Fatal(err)
	}
	if session.RefreshToken != "refresh" {
		t.Errorf("RefreshToken = %q, want %q", session.RefreshToken, "refresh")
	}
}

func confidentialClient(t *testing.T, with ...laraveltest.Option) (*laraveltest.Client, *atcrypto.PrivateKeyP256) {
	t.Helper()

	key, err := atcrypto.GeneratePrivateKeyP256()
	if err != nil {
		t.Fatal(err)
	}

	env := laraveltest.Env(map[string]string{
		"APP_NAME":                  "Heft",
		"APP_URL":                   "https://heft.example",
		"ATPROTO_OAUTH_PRIVATE_KEY": key.Multibase(),
	})

	return tests.New(t, append([]laraveltest.Option{env}, with...)...), key
}
