package atproto

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/bluesky-social/indigo/atproto/atclient"
	"github.com/bluesky-social/indigo/atproto/syntax"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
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
	Reps        int    `json:"reps,omitempty"`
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
// keeps that edit, and PushLog returns it so the web app can take it.
func PushLog(ctx context.Context, pds *atclient.APIClient, changes Changes) (Log, error) {
	newer := Log{Lines: []Line{}, Routines: []Routine{}}

	lines, err := getRecords[lineRecord](ctx, pds, LineCollection, keys(changes.Lines, func(l Line) string { return l.Key }))
	if err != nil {
		return Log{}, err
	}
	routines, err := getRecords[routineRecord](ctx, pds, RoutineCollection, keys(changes.Routines, func(r Routine) string { return r.Key }))
	if err != nil {
		return Log{}, err
	}
	deletedLines, err := getRecords[lineRecord](ctx, pds, LineCollection, changes.Deleted.Lines)
	if err != nil {
		return Log{}, err
	}
	deletedRoutines, err := getRecords[routineRecord](ctx, pds, RoutineCollection, changes.Deleted.Routines)
	if err != nil {
		return Log{}, err
	}

	var writes []write
	for _, line := range changes.Lines {
		stored, exists := lines[line.Key]
		if exists && stored.editedAfter(line.UpdatedAt) {
			newer.Lines = append(newer.Lines, stored.line(line.Key))
			continue
		}
		writes = append(writes, put(exists, LineCollection, line.Key, newLineRecord(line)))
	}
	for _, routine := range changes.Routines {
		stored, exists := routines[routine.Key]
		if exists && stored.editedAfter(routine.UpdatedAt) {
			newer.Routines = append(newer.Routines, stored.routine(routine.Key))
			continue
		}
		writes = append(writes, put(exists, RoutineCollection, routine.Key, newRoutineRecord(routine)))
	}
	for key := range deletedLines {
		writes = append(writes, write{Type: "com.atproto.space.applyWrites#delete", Collection: LineCollection, Rkey: key})
	}
	for key := range deletedRoutines {
		writes = append(writes, write{Type: "com.atproto.space.applyWrites#delete", Collection: RoutineCollection, Rkey: key})
	}

	// A PDS takes at most 200 writes at once...
	for batch := range slices.Chunk(writes, 200) {
		err := pds.Post(ctx, "com.atproto.space.applyWrites", map[string]any{
			"space":  logSpace(pds),
			"repo":   pds.AccountDID.String(),
			"writes": batch,
		}, nil)
		if err != nil {
			return Log{}, fmt.Errorf("writing to the workout log: %w", err)
		}
	}

	return newer, nil
}

func newLineRecord(l Line) lineRecord {
	parsed := engine.ParseLine(l.Text)

	return lineRecord{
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
		if err := pds.Get(ctx, "com.atproto.space.listRecords", params, &page); err != nil {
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
			err := pds.Get(ctx, "com.atproto.space.getRecord", map[string]any{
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
