package feature_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"sync"
	"testing"

	"github.com/bluesky-social/indigo/atproto/atcrypto"
	"github.com/bluesky-social/indigo/atproto/atdata"
	"github.com/bluesky-social/indigo/atproto/auth/oauth"
	"github.com/bluesky-social/indigo/atproto/identity"
	"github.com/bluesky-social/indigo/atproto/lexicon"
	"github.com/bluesky-social/indigo/atproto/syntax"
	"go.laravel.com/laraveltest"

	"app/atproto"
	"app/database/factories"
	"app/models"
	"app/services"
)

// fakePDS answers the com.atproto.space calls Heft makes for one account. Like
// a PDS that knows Heft's lexicons, it rejects records that don't match them.
type fakePDS struct {
	t       *testing.T
	did     string
	catalog *lexicon.BaseCatalog
	url     string

	mu      sync.Mutex
	spaces  []string
	records map[string]map[string]json.RawMessage
	// calls counts requests by path.
	calls map[string]int
	// noSpaces makes the fake answer like a PDS without private spaces.
	noSpaces bool
	// rateLimit, when set, makes the fake refuse writes like a PDS whose write
	// limit is used up, answering with these headers.
	rateLimit http.Header
}

func newFakePDS(t *testing.T, did string) *fakePDS {
	t.Helper()

	catalog := lexicon.NewBaseCatalog()
	if err := catalog.LoadDirectory("../../../lexicons"); err != nil {
		t.Fatal(err)
	}

	pds := &fakePDS{t: t, did: did, catalog: catalog, records: map[string]map[string]json.RawMessage{}, calls: map[string]int{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /oauth/token", pds.token)
	mux.HandleFunc("POST /xrpc/com.atproto.space.createSpace", pds.createSpace)
	mux.HandleFunc("GET /xrpc/com.atproto.space.listRecords", pds.listRecords)
	mux.HandleFunc("GET /xrpc/com.atproto.space.getRecord", pds.getRecord)
	mux.HandleFunc("POST /xrpc/com.atproto.space.applyWrites", pds.applyWrites)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pds.mu.Lock()
		pds.calls[r.URL.Path]++
		pds.mu.Unlock()
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	pds.url = server.URL

	return pds
}

// login returns a client logged in as the fake PDS's account, through an
// OAuth session that points at the fake PDS.
func (p *fakePDS) login(client *laraveltest.Client) (*laraveltest.Client, models.User) {
	p.t.Helper()

	user := client.Create(factories.User, func(u *models.User) { u.DID = p.did })

	dpopKey, err := atcrypto.GeneratePrivateKeyP256()
	if err != nil {
		p.t.Fatal(err)
	}
	err = atproto.Store{}.SaveSession(client.Context(), oauth.ClientSessionData{
		AccountDID:              syntax.DID(p.did),
		SessionID:               "fake",
		HostURL:                 p.url,
		AuthServerURL:           p.url,
		AccessToken:             "access",
		RefreshToken:            "refresh",
		DPoPPrivateKeyMultibase: dpopKey.Multibase(),
	})
	if err != nil {
		p.t.Fatal(err)
	}
	// The real client only reaches public hosts, which the fake isn't...
	services.From(client.Context()).ATProto.Client = http.DefaultClient
	p.mu.Lock()
	p.spaces = append(p.spaces, p.space())
	p.mu.Unlock()

	return client.ActingAs(&user).WithSession(map[string]any{atproto.SessionKey: "fake"}), user
}

func (p *fakePDS) space() string {
	return "at:space/" + p.did + "/" + atproto.LogSpaceType + "/self"
}

func (p *fakePDS) put(collection, key string, record any) {
	p.t.Helper()

	value, err := json.Marshal(record)
	if err != nil {
		p.t.Fatal(err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.records[collection] == nil {
		p.records[collection] = map[string]json.RawMessage{}
	}
	p.records[collection][key] = value
}

func (p *fakePDS) record(collection, key string) map[string]any {
	p.t.Helper()

	p.mu.Lock()
	defer p.mu.Unlock()
	value, ok := p.records[collection][key]
	if !ok {
		return nil
	}
	var record map[string]any
	if err := json.Unmarshal(value, &record); err != nil {
		p.t.Fatal(err)
	}

	return record
}

// startLogin returns the state of a login that the fake PDS's authorization
// server is about to send back to the callback, with the code "code".
func (p *fakePDS) startLogin(client *laraveltest.Client) string {
	p.t.Helper()

	app := services.From(client.Context()).ATProto
	app.Client = http.DefaultClient
	directory := identity.NewMockDirectory()
	directory.Insert(identity.Identity{
		DID:      syntax.DID(p.did),
		Handle:   "lifter.example",
		Services: map[string]identity.ServiceEndpoint{"atproto_pds": {Type: "AtprotoPersonalDataServer", URL: p.url}},
	})
	app.Dir = directory

	dpopKey, err := atcrypto.GeneratePrivateKeyP256()
	if err != nil {
		p.t.Fatal(err)
	}
	accountDID := syntax.DID(p.did)
	err = atproto.Store{}.SaveAuthRequestInfo(client.Context(), oauth.AuthRequestData{
		State:                   "login-state",
		AuthServerURL:           p.url,
		AccountDID:              &accountDID,
		Scopes:                  []string{"atproto"},
		AuthServerTokenEndpoint: p.url + "/oauth/token",
		PKCEVerifier:            "verifier",
		DPoPPrivateKeyMultibase: dpopKey.Multibase(),
	})
	if err != nil {
		p.t.Fatal(err)
	}

	return "login-state"
}

func (p *fakePDS) token(w http.ResponseWriter, r *http.Request) {
	if r.FormValue("code") != "code" {
		xrpcError(w, "invalid_grant", "unknown code")
		return
	}
	writeJSON(w, map[string]any{
		"sub": p.did, "scope": atproto.Scope, "token_type": "DPoP", "expires_in": 3600,
		"access_token": "access", "refresh_token": "refresh",
	})
}

func (p *fakePDS) createSpace(w http.ResponseWriter, r *http.Request) {
	if p.noSpaces {
		xrpcErrorStatus(w, http.StatusNotImplemented, "MethodNotImplemented", "Method Not Implemented")
		return
	}
	var input struct {
		SpaceType string `json:"spaceType"`
		Skey      string `json:"skey"`
		Policy    struct {
			Type string `json:"$type"`
		} `json:"policy"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		xrpcError(w, "InvalidRequest", err.Error())
		return
	}
	if input.Policy.Type != "com.atproto.personalspace.policy" {
		xrpcError(w, "InvalidRequest", "unexpected policy "+input.Policy.Type)
		return
	}

	space := "at:space/" + p.did + "/" + input.SpaceType + "/" + input.Skey
	p.mu.Lock()
	defer p.mu.Unlock()
	if slices.Contains(p.spaces, space) {
		xrpcError(w, "SpaceAlreadyExists", "")
		return
	}
	p.spaces = append(p.spaces, space)
	writeJSON(w, map[string]string{"space": space})
}

func (p *fakePDS) listRecords(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if !p.checkTarget(w, query.Get("space"), query.Get("repo")) {
		return
	}
	limit, err := strconv.Atoi(query.Get("limit"))
	if err != nil || limit < 1 || limit > 100 {
		xrpcError(w, "InvalidRequest", "limit must be 1 to 100")
		return
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	collection := p.records[query.Get("collection")]
	keys := slices.Sorted(func(yield func(string) bool) {
		for key := range collection {
			if key > query.Get("cursor") && !yield(key) {
				return
			}
		}
	})

	type record struct {
		Rkey  string          `json:"rkey"`
		Value json.RawMessage `json:"value"`
	}
	page := struct {
		Cursor  string   `json:"cursor,omitempty"`
		Records []record `json:"records"`
	}{Records: []record{}}
	for _, key := range keys[:min(limit, len(keys))] {
		page.Records = append(page.Records, record{Rkey: key, Value: collection[key]})
	}
	if len(keys) > limit {
		page.Cursor = keys[limit-1]
	}
	writeJSON(w, page)
}

func (p *fakePDS) getRecord(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if !p.checkTarget(w, query.Get("space"), query.Get("repo")) {
		return
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	value, ok := p.records[query.Get("collection")][query.Get("rkey")]
	if !ok {
		xrpcError(w, "RecordNotFound", "")
		return
	}
	writeJSON(w, map[string]any{"value": value})
}

func (p *fakePDS) applyWrites(w http.ResponseWriter, r *http.Request) {
	if p.rateLimit != nil {
		maps.Copy(w.Header(), p.rateLimit)
		xrpcErrorStatus(w, http.StatusTooManyRequests, "RateLimitExceeded", "Rate Limit Exceeded")
		return
	}
	var input struct {
		Space  string `json:"space"`
		Repo   string `json:"repo"`
		Writes []struct {
			Type       string          `json:"$type"`
			Collection string          `json:"collection"`
			Rkey       string          `json:"rkey"`
			Value      json.RawMessage `json:"value"`
		} `json:"writes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		xrpcError(w, "InvalidRequest", err.Error())
		return
	}
	if !p.checkTarget(w, input.Space, input.Repo) {
		return
	}
	if len(input.Writes) > 200 {
		xrpcError(w, "InvalidRequest", "Too many writes. Max: 200")
		return
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	for _, write := range input.Writes {
		_, exists := p.records[write.Collection][write.Rkey]
		switch write.Type {
		case "com.atproto.space.applyWrites#create", "com.atproto.space.applyWrites#update":
			if exists != (write.Type == "com.atproto.space.applyWrites#update") {
				xrpcError(w, "InvalidRequest", fmt.Sprintf("%s of %s %s, which exists: %v", write.Type, write.Collection, write.Rkey, exists))
				return
			}
			if err := p.validate(write.Collection, write.Value); err != nil {
				xrpcError(w, "InvalidRecord", err.Error())
				return
			}
		case "com.atproto.space.applyWrites#delete":
			if !exists {
				xrpcError(w, "InvalidRequest", "delete of missing record "+write.Rkey)
				return
			}
		default:
			xrpcError(w, "InvalidRequest", "unknown write "+write.Type)
			return
		}
	}
	for _, write := range input.Writes {
		if p.records[write.Collection] == nil {
			p.records[write.Collection] = map[string]json.RawMessage{}
		}
		if write.Type == "com.atproto.space.applyWrites#delete" {
			delete(p.records[write.Collection], write.Rkey)
			continue
		}
		p.records[write.Collection][write.Rkey] = write.Value
	}
	writeJSON(w, map[string]any{"results": []any{}})
}

func (p *fakePDS) checkTarget(w http.ResponseWriter, space, repo string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if repo != p.did {
		xrpcError(w, "RepoNotFound", "")
		return false
	}
	if !slices.Contains(p.spaces, space) {
		xrpcError(w, "SpaceNotFound", "")
		return false
	}

	return true
}

func (p *fakePDS) validate(collection string, value json.RawMessage) error {
	record, err := atdata.UnmarshalJSON(value)
	if err != nil {
		return err
	}

	return lexicon.ValidateRecord(p.catalog, record, collection, 0)
}

func xrpcError(w http.ResponseWriter, name, message string) {
	xrpcErrorStatus(w, http.StatusBadRequest, name, message)
}

func xrpcErrorStatus(w http.ResponseWriter, status int, name, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": name, "message": message})
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}
