package atproto

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/bluesky-social/indigo/atproto/atclient"
	"github.com/bluesky-social/indigo/atproto/syntax"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"golang.org/x/sync/errgroup"
	"heft/engine"
)

// The workout log lives in a personal space that only its owner, and the apps
// they allow, can read. lexicons/page/heft describes all three.
const (
	LogSpaceType      = "page.heft.log"
	LineCollection    = "page.heft.line"
	RoutineCollection = "page.heft.routine"
)

// Scope asks for the workout log space and nothing else: reading and writing
// its records, and creating it on the first login...
const Scope = "atproto space:" + LogSpaceType + "?skey=self&collection=" + LineCollection + "&collection=" + RoutineCollection +
	"&action=read_self&action=create&action=update&action=delete&manage=create"

// Line is one line of a day's notes as the web app holds it.
type Line struct {
	Key       string    `json:"key"`
	Date      string    `json:"date"`
	Position  int       `json:"position"`
	Text      string    `json:"text"`
	Status    string    `json:"status"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func (l *Line) Rules() validation.Rules {
	return validation.For(l,
		rule.Field(&l.Key, rule.Required, recordKey),
		rule.Field(&l.Date, rule.Required, rule.DateFormat(time.DateOnly)),
		rule.Field(&l.Position, rule.Min(0)),
		rule.Field(&l.Text, rule.Max(500)),
		rule.Field(&l.Status, rule.Required, rule.In("planned", "done")),
		rule.Field(&l.UpdatedAt, rule.Required),
	)
}

// Routine is a routine as the web app holds it.
type Routine struct {
	Key       string    `json:"key"`
	Title     string    `json:"title"`
	Lines     []string  `json:"lines"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func (r *Routine) Rules() validation.Rules {
	return validation.For(r,
		rule.Field(&r.Key, rule.Required, recordKey),
		rule.Field(&r.Title, rule.Required, rule.Max(100)),
		rule.Field(&r.Lines, rule.Max(200), rule.Each(rule.Max(500))),
		rule.Field(&r.UpdatedAt, rule.Required),
	)
}

// Log is the whole workout log, or the part of it a push found newer edits of.
type Log struct {
	Lines    []Line    `json:"lines"`
	Routines []Routine `json:"routines"`
}

// Changes are the edits the web app made since it last synced.
type Changes struct {
	Lines    []Line    `json:"lines"`
	Routines []Routine `json:"routines"`
	Deleted  Deleted   `json:"deleted"`
}

type Deleted struct {
	Lines    []string `json:"lines"`
	Routines []string `json:"routines"`
}

func (c *Changes) Rules() validation.Rules {
	return validation.For(c,
		rule.Field(&c.Lines, rule.Max(200)),
		rule.Field(&c.Routines, rule.Max(50)),
	)
}

func (d *Deleted) Rules() validation.Rules {
	return validation.For(d,
		rule.Field(&d.Lines, rule.Max(200), rule.Each(recordKey)),
		rule.Field(&d.Routines, rule.Max(50), rule.Each(recordKey)),
	)
}

// The web app names records with TIDs it makes itself, so it can create them offline...
var recordKey = rule.Regex(`^[234567abcdefghij][234567abcdefghijklmnopqrstuvwxyz]{12}$`)

// lineRecord is a page.heft.line record: the line as written, plus the values
// the engine reads from it, so other apps needn't parse Heft's notation.
type lineRecord struct {
	Type        string `json:"$type"`
	Text        string `json:"text"`
	Date        string `json:"date"`
	Status      string `json:"status"`
	Position    int    `json:"position"`
	UpdatedAt   string `json:"updatedAt"`
	Name        string `json:"name,omitempty"`
	Sets        int    `json:"sets,omitempty"`
	Reps        int    `json:"reps,omitempty"`
	SetReps     []int  `json:"setReps,omitempty"`
	Weight      string `json:"weight,omitempty"`
	Unit        string `json:"unit,omitempty"`
	Seconds     int    `json:"seconds,omitempty"`
	Metres      int    `json:"metres,omitempty"`
	Effort      string `json:"effort,omitempty"`
	EffortScale string `json:"effortScale,omitempty"`
}

type routineRecord struct {
	Type      string   `json:"$type"`
	Title     string   `json:"title"`
	Lines     []string `json:"lines"`
	UpdatedAt string   `json:"updatedAt"`
}

// ErrSpacesUnsupported reports a PDS that refused to create the workout log
// space, such as one that doesn't implement private spaces yet.
var ErrSpacesUnsupported = errors.New("atproto: the PDS can't create private spaces")

// CreateLogSpace creates the account's workout log space unless it has one.
func CreateLogSpace(ctx context.Context, pds *atclient.APIClient) error {
	err := pds.Post(ctx, "com.atproto.space.createSpace", map[string]any{
		"spaceType": LogSpaceType,
		"skey":      "self",
		"policy":    map[string]any{"$type": "com.atproto.personalspace.policy"},
	}, nil)
	if isAPIError(err, "SpaceAlreadyExists") {
		return nil
	}
	if isRefusal(err) {
		return fmt.Errorf("%w: %w", ErrSpacesUnsupported, err)
	}
	if err != nil {
		return fmt.Errorf("creating the workout log space: %w", err)
	}

	return nil
}

// PullLog reads the whole workout log.
func PullLog(ctx context.Context, pds *atclient.APIClient) (Log, error) {
	lines, err := listRecords[lineRecord](ctx, pds, LineCollection)
	if err != nil {
		return Log{}, err
	}
	routines, err := listRecords[routineRecord](ctx, pds, RoutineCollection)
	if err != nil {
		return Log{}, err
	}

	log := Log{Lines: []Line{}, Routines: []Routine{}}
	for key, record := range lines {
		log.Lines = append(log.Lines, record.line(key))
	}
	for key, record := range routines {
		log.Routines = append(log.Routines, record.routine(key))
	}
	slices.SortFunc(log.Lines, func(a, b Line) int {
		if a.Date != b.Date {
			return cmp.Compare(a.Date, b.Date)
		}
		return a.Position - b.Position
	})
	slices.SortFunc(log.Routines, func(a, b Routine) int { return cmp.Compare(a.Key, b.Key) })

	return log, nil
}

// PushLog writes changes to the workout log. A record edited later elsewhere
// keeps that edit, and a record deleted after the change was made stays
// deleted. PushLog returns both kinds so the web app can take them.
func PushLog(ctx context.Context, pds *atclient.APIClient, changes Changes) (Changes, error) {
	kept := Changes{Lines: []Line{}, Routines: []Routine{}, Deleted: Deleted{Lines: []string{}, Routines: []string{}}}

	lines, err := readRecords[lineRecord](ctx, pds, LineCollection, append(keys(changes.Lines, func(l Line) string { return l.Key }), changes.Deleted.Lines...))
	if err != nil {
		return Changes{}, err
	}
	routines, err := readRecords[routineRecord](ctx, pds, RoutineCollection, append(keys(changes.Routines, func(r Routine) string { return r.Key }), changes.Deleted.Routines...))
	if err != nil {
		return Changes{}, err
	}
	tombstones, err := findTombstones(ctx, *pds.AccountDID, changes)
	if err != nil {
		return Changes{}, err
	}

	var writes []write
	for _, line := range changes.Lines {
		stored, exists := lines[line.Key]
		switch {
		case exists && stored.editedAfter(line.UpdatedAt):
			kept.Lines = append(kept.Lines, stored.line(line.Key))
		case !exists && tombstones.deletedAfter(LineCollection, line.Key, line.UpdatedAt):
			kept.Deleted.Lines = append(kept.Deleted.Lines, line.Key)
		default:
			writes = append(writes, put(exists, LineCollection, line.Key, newLineRecord(line)))
		}
	}
	for _, routine := range changes.Routines {
		stored, exists := routines[routine.Key]
		switch {
		case exists && stored.editedAfter(routine.UpdatedAt):
			kept.Routines = append(kept.Routines, stored.routine(routine.Key))
		case !exists && tombstones.deletedAfter(RoutineCollection, routine.Key, routine.UpdatedAt):
			kept.Deleted.Routines = append(kept.Deleted.Routines, routine.Key)
		default:
			writes = append(writes, put(exists, RoutineCollection, routine.Key, newRoutineRecord(routine)))
		}
	}
	for _, key := range changes.Deleted.Lines {
		if _, exists := lines[key]; exists {
			writes = append(writes, write{Type: "com.atproto.space.applyWrites#delete", Collection: LineCollection, Rkey: key})
		}
	}
	for _, key := range changes.Deleted.Routines {
		if _, exists := routines[key]; exists {
			writes = append(writes, write{Type: "com.atproto.space.applyWrites#delete", Collection: RoutineCollection, Rkey: key})
		}
	}

	if err := saveTombstones(ctx, *pds.AccountDID, changes.Deleted); err != nil {
		return Changes{}, err
	}

	// A PDS takes at most 200 writes at once...
	for batch := range slices.Chunk(writes, 200) {
		err := post(ctx, pds, "com.atproto.space.applyWrites", map[string]any{
			"space":  logSpace(pds),
			"repo":   pds.AccountDID.String(),
			"writes": batch,
		}, nil)
		if err != nil {
			return Changes{}, fmt.Errorf("writing to the workout log: %w", err)
		}
	}

	return kept, nil
}

// tombstones holds when records were deleted, by collection and key. Heft
// keeps them in its database, since a deleted record leaves no trace in the
// space to tell a stale edit from a new record...
type tombstones map[recordRef]time.Time

type recordRef struct{ collection, key string }

func findTombstones(ctx context.Context, did syntax.DID, changes Changes) (tombstones, error) {
	edited := append(keys(changes.Lines, func(l Line) string { return l.Key }), keys(changes.Routines, func(r Routine) string { return r.Key })...)

	type row struct {
		Collection string
		Rkey       string
		DeletedAt  time.Time
	}
	rows, err := db.Table("deleted_records").
		WhereEq("did", did.String()).
		WhereIn("rkey", edited).
		Get[row](ctx)
	if err != nil {
		return nil, fmt.Errorf("reading deleted records: %w", err)
	}

	found := tombstones{}
	for _, row := range rows {
		found[recordRef{row.Collection, row.Rkey}] = row.DeletedAt
	}

	return found, nil
}

func (t tombstones) deletedAfter(collection, key string, editedAt time.Time) bool {
	deletedAt, ok := t[recordRef{collection, key}]

	return ok && deletedAt.After(editedAt)
}

func saveTombstones(ctx context.Context, did syntax.DID, deleted Deleted) error {
	now := date.Now(ctx)

	var rows []db.Values
	for _, key := range deleted.Lines {
		rows = append(rows, db.Values{"did": did.String(), "collection": LineCollection, "rkey": key, "deleted_at": now})
	}
	for _, key := range deleted.Routines {
		rows = append(rows, db.Values{"did": did.String(), "collection": RoutineCollection, "rkey": key, "deleted_at": now})
	}
	if len(rows) == 0 {
		return nil
	}

	_, err := db.Table("deleted_records").Upsert(ctx, rows, []string{"did", "collection", "rkey"}, []string{"deleted_at"})
	if err != nil {
		return fmt.Errorf("saving deleted records: %w", err)
	}

	return nil
}

func newLineRecord(l Line) lineRecord {
	parsed := engine.ParseLine(l.Text)

	record := lineRecord{
		Type:        LineCollection,
		Text:        l.Text,
		Date:        l.Date,
		Status:      l.Status,
		Position:    l.Position,
		UpdatedAt:   datetime(l.UpdatedAt),
		Name:        parsed.Name,
		Reps:        parsed.Set.Reps,
		Weight:      parsed.Set.Weight,
		Unit:        parsed.Set.Unit,
		Seconds:     parsed.Set.Seconds,
		Metres:      parsed.Set.Metres,
		Effort:      parsed.Set.Effort,
		EffortScale: parsed.Set.EffortScale,
	}
	if parsed.Set.Sets > 1 {
		record.Sets = parsed.Set.Sets
	}
	if reps := listedReps(l.Text, parsed); len(reps) > 1 {
		record.Reps, record.SetReps = 0, reps
	}

	return record
}

// listedReps returns the reps of each set of a line such as "Pull ups 8,8,7",
// where the engine's Set holds only the first.
func listedReps(text string, parsed engine.Line) []int {
	var reps []int
	for _, token := range parsed.Tokens {
		if token.Kind == engine.Reps {
			// The engine only reads whole reps, though it allows them written as 8.0...
			n, _ := strconv.ParseFloat(text[token.Number.Start:token.Number.End], 64)
			reps = append(reps, int(n))
		}
	}

	return reps
}

func (r lineRecord) line(key string) Line {
	return Line{Key: key, Date: r.Date, Position: r.Position, Text: r.Text, Status: r.Status, UpdatedAt: parseDatetime(r.UpdatedAt)}
}

func (r lineRecord) editedAfter(t time.Time) bool {
	return parseDatetime(r.UpdatedAt).After(t)
}

func newRoutineRecord(r Routine) routineRecord {
	lines := r.Lines
	if lines == nil {
		lines = []string{}
	}

	return routineRecord{Type: RoutineCollection, Title: r.Title, Lines: lines, UpdatedAt: datetime(r.UpdatedAt)}
}

func (r routineRecord) routine(key string) Routine {
	return Routine{Key: key, Title: r.Title, Lines: r.Lines, UpdatedAt: parseDatetime(r.UpdatedAt)}
}

func (r routineRecord) editedAfter(t time.Time) bool {
	return parseDatetime(r.UpdatedAt).After(t)
}

type write struct {
	Type       string `json:"$type"`
	Collection string `json:"collection"`
	Rkey       string `json:"rkey"`
	Value      any    `json:"value,omitempty"`
}

func put(exists bool, collection, key string, value any) write {
	action := "create"
	if exists {
		action = "update"
	}

	return write{Type: "com.atproto.space.applyWrites#" + action, Collection: collection, Rkey: key, Value: value}
}

// readRecords reads the records of collection that exist among keys, by key.
// Reading each key costs a read per record pushed, and paging through the
// collection a read per 100 records stored. Most pushes carry a few lines into
// a large log, and the big ones are mostly first uploads into a small one...
func readRecords[T any](ctx context.Context, pds *atclient.APIClient, collection string, keys []string) (map[string]T, error) {
	if len(keys) > 10 {
		return listRecords[T](ctx, pds, collection)
	}

	return getRecords[T](ctx, pds, collection, keys)
}

// listRecords reads every record of collection in the log space, by key.
func listRecords[T any](ctx context.Context, pds *atclient.APIClient, collection string) (map[string]T, error) {
	records := map[string]T{}
	cursor := ""
	for {
		params := map[string]any{
			"space":      logSpace(pds),
			"repo":       pds.AccountDID.String(),
			"collection": collection,
			"limit":      100,
		}
		if cursor != "" {
			params["cursor"] = cursor
		}

		var page struct {
			Cursor  string `json:"cursor"`
			Records []struct {
				Rkey  string `json:"rkey"`
				Value T      `json:"value"`
			} `json:"records"`
		}
		if err := get(ctx, pds, "com.atproto.space.listRecords", params, &page); err != nil {
			return nil, fmt.Errorf("listing %s: %w", collection, err)
		}
		for _, record := range page.Records {
			records[record.Rkey] = record.Value
		}

		if page.Cursor == "" || len(page.Records) == 0 {
			return records, nil
		}
		cursor = page.Cursor
	}
}

// getRecords reads the records of collection that exist among keys, by key.
func getRecords[T any](ctx context.Context, pds *atclient.APIClient, collection string, keys []string) (map[string]T, error) {
	values := make([]*T, len(keys))

	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(8)
	for i, key := range keys {
		group.Go(func() error {
			var record struct {
				Value T `json:"value"`
			}
			err := get(ctx, pds, "com.atproto.space.getRecord", map[string]any{
				"space":      logSpace(pds),
				"repo":       pds.AccountDID.String(),
				"collection": collection,
				"rkey":       key,
			}, &record)
			if isAPIError(err, "RecordNotFound") {
				return nil
			}
			if err != nil {
				return fmt.Errorf("reading %s %s: %w", collection, key, err)
			}
			values[i] = &record.Value

			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}

	records := map[string]T{}
	for i, value := range values {
		if value != nil {
			records[keys[i]] = *value
		}
	}

	return records, nil
}

func logSpace(pds *atclient.APIClient) string {
	return string(syntax.NewSpaceRef(*pds.AccountDID, LogSpaceType, "self"))
}

func isAPIError(err error, name string) bool {
	apiErr, ok := errors.AsType[*atclient.APIError](err)

	return ok && apiErr.Name == name
}

// get and post call the PDS as APIClient.Get and Post do, except that a rate
// limit answers with when to try again, which atclient.APIError leaves out.
func get(ctx context.Context, pds *atclient.APIClient, endpoint syntax.NSID, params map[string]any, out any) error {
	query, err := atclient.ParseParams(params)
	if err != nil {
		return err
	}
	req := atclient.NewAPIRequest(http.MethodGet, endpoint, nil)
	req.QueryParams = query

	return send(ctx, pds, req, out)
}

func post(ctx context.Context, pds *atclient.APIClient, endpoint syntax.NSID, body any, out any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req := atclient.NewAPIRequest(http.MethodPost, endpoint, bytes.NewReader(data))
	req.Headers.Set("Content-Type", "application/json")

	return send(ctx, pds, req, out)
}

func send(ctx context.Context, pds *atclient.APIClient, req *atclient.APIRequest, out any) error {
	req.Headers.Set("Accept", "application/json")
	resp, err := pds.Do(ctx, req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := &atclient.APIError{StatusCode: resp.StatusCode}
		var body atclient.ErrorBody
		if json.NewDecoder(resp.Body).Decode(&body) == nil {
			apiErr.Name, apiErr.Message = body.Name, body.Message
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			return rateLimited(ctx, resp.Header, apiErr)
		}
		return apiErr
	}
	if out == nil {
		_, err := io.Copy(io.Discard, resp.Body)
		return err
	}

	return json.NewDecoder(resp.Body).Decode(out)
}

// rateLimited stays a 429 for the web app, with the PDS's own time to try
// again: Retry-After, or else RateLimit-Reset, which atproto servers send as
// a Unix time.
func rateLimited(ctx context.Context, header http.Header, cause error) error {
	refusal := &web.Error{
		Status:  http.StatusTooManyRequests,
		Message: "Your server is limiting how fast Heft can sync. Try again later.",
		Err:     cause,
	}

	retryAfter := header.Get("Retry-After")
	if reset, err := strconv.ParseInt(header.Get("RateLimit-Reset"), 10, 64); retryAfter == "" && err == nil {
		retryAfter = strconv.FormatInt(max(0, reset-date.Now(ctx).Unix()), 10)
	}
	if retryAfter != "" {
		refusal.Header = http.Header{"Retry-After": {retryAfter}}
	}

	return refusal
}

// isRefusal reports an answer that trying again won't change: a client error
// other than a rate limit, or 501, which servers send for methods they lack.
func isRefusal(err error) bool {
	apiErr, ok := errors.AsType[*atclient.APIError](err)
	if !ok {
		return false
	}

	return apiErr.StatusCode == http.StatusNotImplemented ||
		apiErr.StatusCode >= 400 && apiErr.StatusCode < 500 && apiErr.StatusCode != http.StatusTooManyRequests
}

func keys[T any](items []T, key func(T) string) []string {
	keys := make([]string, len(items))
	for i, item := range items {
		keys[i] = key(item)
	}

	return keys
}

func datetime(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

func parseDatetime(raw string) time.Time {
	t, _ := syntax.ParseDatetimeTime(raw)

	return t
}
