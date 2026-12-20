// Package atproto logs users in with their atproto account and talks to their
// PDS on their behalf.
package atproto

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/bluesky-social/indigo/atproto/atclient"
	"github.com/bluesky-social/indigo/atproto/atcrypto"
	"github.com/bluesky-social/indigo/atproto/auth/oauth"
	"github.com/bluesky-social/indigo/atproto/identity"
	"github.com/bluesky-social/indigo/atproto/syntax"
	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/models"
)

// SessionKey holds the ID of the OAuth session behind the current login.
const SessionKey = "atproto_session_id"

// ErrUnknownAccount reports a login identifier that doesn't lead to an atproto
// account.
var ErrUnknownAccount = errors.New("atproto: unknown account")

// ErrUnreachable reports a server that a login needs, such as a DID's
// directory or the account's authorization server, that didn't answer.
var ErrUnreachable = errors.New("atproto: a server the login needs didn't answer")

// OAuth is the application's atproto OAuth client.
type OAuth struct {
	*oauth.ClientApp

	name     string
	url      string
	loopback bool
	err      error
}

// NewOAuth builds the client for the application at appURL. A localhost URL
// gets a loopback client, which atproto allows without hosted metadata. Any
// other URL gets a confidential client that authenticates with privateKey, a
// multibase P-256 key.
func NewOAuth(name, appURL, scope, privateKey string) *OAuth {
	scopes := strings.Fields(scope)
	o := &OAuth{name: name, url: appURL}

	u, err := url.Parse(appURL)
	if err != nil {
		o.err = fmt.Errorf("atproto: APP_URL: %w", err)
	}

	if err == nil && isLoopback(u) {
		config := oauth.NewLocalhostConfig(loopbackCallback(u), scopes)
		o.ClientApp = oauth.NewClientApp(&config, Store{})
		o.loopback = true

		return o
	}

	config := oauth.NewPublicConfig(appURL+"/oauth/client-metadata.json", appURL+"/oauth/callback", scopes)
	o.ClientApp = oauth.NewClientApp(&config, Store{})
	if o.err == nil {
		o.err = setClientKey(&config, privateKey)
	}

	return o
}

// Loopback reports whether this is the local development client, which has no
// metadata document or keys of its own.
func (o *OAuth) Loopback() bool {
	return o.loopback
}

// Ready reports why the client can't log anyone in, such as a missing key.
func (o *OAuth) Ready() error {
	return o.err
}

// ClientMetadata returns the document that the client ID points to.
func (o *OAuth) ClientMetadata() oauth.ClientMetadata {
	metadata := o.Config.ClientMetadata()
	jwksURL := o.url + "/oauth/jwks.json"
	metadata.JWKSURI = &jwksURL
	metadata.ClientName = &o.name
	metadata.ClientURI = &o.url

	return metadata
}

// StartLogin sends a pushed authorization request for identifier, a handle,
// DID or PDS URL. It returns the authorization page to send the browser to,
// and the state that the callback will carry back.
func (o *OAuth) StartLogin(ctx context.Context, identifier string) (redirectURL, state string, err error) {
	if o.err != nil {
		return "", "", o.err
	}

	metadata, did, err := o.resolve(ctx, identifier)
	if err != nil {
		return "", "", err
	}

	loginHint := ""
	if did != "" {
		loginHint = identifier
	}
	info, err := o.SendAuthRequest(ctx, metadata, o.Config.Scopes, loginHint)
	if err != nil {
		return "", "", fmt.Errorf("sending auth request: %w", err)
	}
	if did != "" {
		info.AccountDID = &did
	}

	if err := o.Store.SaveAuthRequestInfo(ctx, *info); err != nil {
		return "", "", fmt.Errorf("saving auth request: %w", err)
	}

	query := url.Values{"client_id": {o.Config.ClientID}, "request_uri": {info.RequestURI}}

	return metadata.AuthorizationEndpoint + "?" + query.Encode(), info.State, nil
}

// PDS returns a client for the logged-in user's PDS. It authenticates with the
// OAuth session behind the current login and refreshes its tokens as needed.
func (o *OAuth) PDS(r *web.Request) (*atclient.APIClient, error) {
	user := models.CurrentUser(r)
	sessionID, ok := r.Session().Value[string](SessionKey)
	if user == nil || !ok {
		return nil, auth.ErrUnauthenticated
	}

	session, err := o.ResumeSession(r, syntax.DID(user.DID), sessionID)
	if err != nil {
		return nil, fmt.Errorf("resuming OAuth session: %w", err)
	}

	return session.APIClient(), nil
}

// resolve finds the authorization server for identifier, and the account's
// DID unless identifier is a server URL.
func (o *OAuth) resolve(ctx context.Context, identifier string) (*oauth.AuthServerMetadata, syntax.DID, error) {
	if strings.HasPrefix(identifier, "https://") {
		authServer := strings.TrimSuffix(identifier, "/")
		// A PDS names its authorization server, while an entryway such as bsky.social is one...
		if named, err := o.Resolver.ResolveAuthServerURL(ctx, authServer); err == nil {
			authServer = named
		}

		metadata, err := o.Resolver.ResolveAuthServerMetadata(ctx, authServer)
		if isUnreachable(err) {
			return nil, "", fmt.Errorf("%w: %w", ErrUnreachable, err)
		}
		if err != nil {
			return nil, "", fmt.Errorf("%w: %w", ErrUnknownAccount, err)
		}

		return metadata, "", nil
	}

	id, err := syntax.ParseAtIdentifier(strings.TrimPrefix(identifier, "@"))
	if err != nil {
		return nil, "", fmt.Errorf("%w: %w", ErrUnknownAccount, err)
	}

	account, err := o.Dir.Lookup(ctx, id)
	if errors.Is(err, identity.ErrDIDResolutionFailed) {
		return nil, "", fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	if isUnknownAccount(err) {
		return nil, "", fmt.Errorf("%w: %w", ErrUnknownAccount, err)
	}
	if err != nil {
		return nil, "", fmt.Errorf("resolving %s: %w", identifier, err)
	}

	pds := account.PDSEndpoint()
	if pds == "" {
		return nil, "", fmt.Errorf("%w: %s has no PDS", ErrUnknownAccount, identifier)
	}

	authServer, err := o.Resolver.ResolveAuthServerURL(ctx, pds)
	if isUnreachable(err) {
		return nil, "", fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	if err != nil {
		return nil, "", fmt.Errorf("resolving auth server of %s: %w", pds, err)
	}

	metadata, err := o.Resolver.ResolveAuthServerMetadata(ctx, authServer)
	if isUnreachable(err) {
		return nil, "", fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	if err != nil {
		return nil, "", fmt.Errorf("fetching auth server metadata: %w", err)
	}

	return metadata, account.DID, nil
}

func isUnknownAccount(err error) bool {
	for _, target := range []error{
		identity.ErrHandleNotFound,
		identity.ErrHandleResolutionFailed,
		identity.ErrHandleMismatch,
		identity.ErrHandleNotDeclared,
		identity.ErrHandleReservedTLD,
		identity.ErrInvalidHandle,
		identity.ErrDIDNotFound,
	} {
		if errors.Is(err, target) {
			return true
		}
	}

	return false
}

// isUnreachable reports a request that got no answer, such as a refused
// connection or a timeout. A host name that doesn't exist got its answer.
func isUnreachable(err error) bool {
	if dnsErr, ok := errors.AsType[*net.DNSError](err); ok && dnsErr.IsNotFound {
		return false
	}
	_, ok := errors.AsType[*url.Error](err)

	return ok
}

func isLoopback(u *url.URL) bool {
	switch u.Hostname() {
	case "localhost", "127.0.0.1", "::1":
		return true
	}

	return false
}

// atproto only accepts 127.0.0.1 or [::1] as a loopback redirect, never localhost...
func loopbackCallback(u *url.URL) string {
	host := "127.0.0.1"
	if port := u.Port(); port != "" {
		host += ":" + port
	}

	return "http://" + host + "/oauth/callback"
}

func setClientKey(config *oauth.ClientConfig, privateKey string) error {
	if privateKey == "" {
		return errors.New("atproto: set ATPROTO_OAUTH_PRIVATE_KEY to a key from `laravel atproto:key`")
	}

	key, err := atcrypto.ParsePrivateMultibase(privateKey)
	if err != nil {
		return fmt.Errorf("atproto: ATPROTO_OAUTH_PRIVATE_KEY: %w", err)
	}
	public, err := key.PublicKey()
	if err != nil {
		return fmt.Errorf("atproto: ATPROTO_OAUTH_PRIVATE_KEY: %w", err)
	}

	// Deriving the key ID from the key gives a rotated key a new ID...
	sum := sha256.Sum256(public.Bytes())

	return config.SetClientSecret(key, hex.EncodeToString(sum[:8]))
}
