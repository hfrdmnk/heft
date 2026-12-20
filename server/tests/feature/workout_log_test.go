package feature_test

import (
	"fmt"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/bluesky-social/indigo/atproto/syntax"
	"go.laravel.com/db"

	"app/atproto"
	"app/services"
	"app/tests"
)

const did = "did:plc:heftfeaturetest"

// nothingKept answers a push whose every change was written.
var nothingKept = map[string]any{"lines": []any{}, "routines": []any{}, "deleted": map[string]any{"lines": []any{}, "routines": []any{}}}

func TestGuestsCantSyncTheLog(t *testing.T) {
	client := tests.New(t)

	client.GetJSON("/api/log").AssertUnauthorized()
	client.PatchJSON("/api/log", map[string]any{}).AssertUnauthorized()
}

func TestPushedLinesAreStoredWithTheirParsedValuesAndPullBack(t *testing.T) {
	client := tests.New(t)
	pds := newFakePDS(t, did)
	user, _ := pds.login(client)

	lines := []map[string]any{
		{"key": "3mabc2222222a", "date": "2026-12-19", "position": 0, "text": "Bench press 5x82,5kg @8", "status": "done", "updatedAt": "2026-12-19T18:00:00Z"},
		{"key": "3mabc2222222b", "date": "2026-12-19", "position": 1, "text": "", "status": "done", "updatedAt": "2026-12-19T18:00:01Z"},
		{"key": "3mabc2222222c", "date": "2026-12-19", "position": 2, "text": " Row 2km 8:30 rir 2 ", "status": "planned", "updatedAt": "2026-12-19T18:00:02Z"},
		{"key": "3mabc2222222d", "date": "2026-12-18", "position": 0, "text": "Squat 3x5x100lb", "status": "done", "updatedAt": "2026-12-18T09:00:00Z"},
		{"key": "3mabc2222222e", "date": "2026-12-19", "position": 3, "text": "Pull ups 8,8,7", "status": "planned", "updatedAt": "2026-12-19T18:00:03Z"},
	}
	user.PatchJSON("/api/log", map[string]any{"lines": lines}).
		AssertOK().
		AssertJSON(nothingKept)

	bench := pds.record(atproto.LineCollection, "3mabc2222222a")
	want := map[string]any{
		"$type": "page.heft.line", "text": "Bench press 5x82,5kg @8", "date": "2026-12-19", "status": "done",
		"position": float64(0), "updatedAt": "2026-12-19T18:00:00.000Z",
		"name": "Bench press", "reps": float64(5), "weight": "82.5", "unit": "kg", "effort": "8", "effortScale": "rpe",
	}
	if fmt.Sprint(bench) != fmt.Sprint(want) {
		t.Errorf("bench record = %v\nwant %v", bench, want)
	}
	blank := pds.record(atproto.LineCollection, "3mabc2222222b")
	if blank["text"] != "" || blank["name"] != nil {
		t.Errorf("blank line record = %v, want empty text and no parsed values", blank)
	}
	row := pds.record(atproto.LineCollection, "3mabc2222222c")
	if row["text"] != " Row 2km 8:30 rir 2 " || row["metres"] != float64(2000) || row["seconds"] != float64(510) || row["effortScale"] != "rir" || row["status"] != "planned" {
		t.Errorf("row record = %v", row)
	}
	squat := pds.record(atproto.LineCollection, "3mabc2222222d")
	if squat["sets"] != float64(3) || squat["reps"] != float64(5) || squat["weight"] != "100" || squat["setReps"] != nil {
		t.Errorf("squat record = %v, want 3 sets of 5 reps at 100", squat)
	}
	pullUps := pds.record(atproto.LineCollection, "3mabc2222222e")
	if pullUps["sets"] != float64(3) || fmt.Sprint(pullUps["setReps"]) != "[8 8 7]" || pullUps["reps"] != nil {
		t.Errorf("pull ups record = %v, want 3 sets of 8, 8 and 7 reps", pullUps)
	}

	user.GetJSON("/api/log").
		AssertOK().
		AssertJSONCount("lines", 5).
		AssertJSONPath("lines.0", lines[3]).
		AssertJSONPath("lines.1", lines[0]).
		AssertJSONPath("lines.2", lines[1]).
		AssertJSONPath("lines.3", lines[2]).
		AssertJSONPath("lines.4", lines[4]).
		AssertJSONCount("routines", 0)
}

func TestRoutinesKeepTheirBlankLines(t *testing.T) {
	client := tests.New(t)
	pds := newFakePDS(t, did)
	user, _ := pds.login(client)

	routine := map[string]any{
		"key": "3mabc2222222r", "title": "Push day", "lines": []string{"Bench 3x8", "", "  Dips 3x10 "}, "updatedAt": "2026-12-19T18:00:00Z",
	}
	user.PatchJSON("/api/log", map[string]any{"routines": []any{routine}}).AssertOK()

	user.GetJSON("/api/log").AssertOK().AssertJSONPath("routines", []any{routine})
}

func TestTheLatestEditOfARecordWins(t *testing.T) {
	client := tests.New(t)
	pds := newFakePDS(t, did)
	user, _ := pds.login(client)
	stored := map[string]any{
		"$type": "page.heft.line", "text": "Bench 5x80kg", "date": "2026-12-19", "status": "done", "position": 0,
		"updatedAt": "2026-12-19T12:00:00.000Z",
	}
	pds.put(atproto.LineCollection, "3mabc2222222a", stored)
	pds.put(atproto.RoutineCollection, "3mabc2222222r", map[string]any{
		"$type": "page.heft.routine", "title": "Legs", "lines": []string{"Squat 5x5"}, "updatedAt": "2026-12-19T12:00:00.000Z",
	})

	older := map[string]any{"key": "3mabc2222222a", "date": "2026-12-19", "position": 0, "text": "Bench 5x70kg", "status": "done", "updatedAt": "2026-12-19T11:59:59.000Z"}
	olderRoutine := map[string]any{"key": "3mabc2222222r", "title": "Old legs", "lines": []string{}, "updatedAt": "2026-12-19T11:00:00.000Z"}
	user.PatchJSON("/api/log", map[string]any{"lines": []any{older}, "routines": []any{olderRoutine}}).
		AssertOK().
		AssertJSONPath("lines", []any{map[string]any{
			"key": "3mabc2222222a", "date": "2026-12-19", "position": 0, "text": "Bench 5x80kg", "status": "done", "updatedAt": "2026-12-19T12:00:00Z",
		}}).
		AssertJSONPath("routines.0.title", "Legs")
	if text := pds.record(atproto.LineCollection, "3mabc2222222a")["text"]; text != "Bench 5x80kg" {
		t.Errorf("an older edit replaced the line: text = %v", text)
	}

	newer := map[string]any{"key": "3mabc2222222a", "date": "2026-12-19", "position": 3, "text": "Bench 5x90kg", "status": "done", "updatedAt": "2026-12-19T12:00:01.000Z"}
	user.PatchJSON("/api/log", map[string]any{"lines": []any{newer}}).
		AssertOK().
		AssertJSON(nothingKept)
	if line := pds.record(atproto.LineCollection, "3mabc2222222a"); line["text"] != "Bench 5x90kg" || line["position"] != float64(3) || line["weight"] != "90" {
		t.Errorf("a newer edit didn't replace the line: %v", line)
	}
}

func TestDeletedRecordsLeaveTheLog(t *testing.T) {
	client := tests.New(t)
	pds := newFakePDS(t, did)
	user, _ := pds.login(client)
	line := map[string]any{"$type": "page.heft.line", "text": "Curl 3x12", "date": "2026-12-19", "status": "done", "position": 0, "updatedAt": "2026-12-19T12:00:00.000Z"}
	pds.put(atproto.LineCollection, "3mabc2222222a", line)
	pds.put(atproto.LineCollection, "3mabc2222222b", line)
	pds.put(atproto.RoutineCollection, "3mabc2222222r", map[string]any{"$type": "page.heft.routine", "title": "Arms", "lines": []string{}, "updatedAt": "2026-12-19T12:00:00.000Z"})

	user.PatchJSON("/api/log", map[string]any{"deleted": map[string]any{
		"lines":    []string{"3mabc2222222a", "3mabc2222222z"},
		"routines": []string{"3mabc2222222r"},
	}}).AssertOK()

	user.GetJSON("/api/log").
		AssertOK().
		AssertJSONCount("lines", 1).
		AssertJSONPath("lines.0.key", "3mabc2222222b").
		AssertJSONCount("routines", 0)
}

func TestPullingReadsEveryPageOfTheLog(t *testing.T) {
	client := tests.New(t)
	pds := newFakePDS(t, did)
	user, _ := pds.login(client)
	for i := range 250 {
		pds.put(atproto.LineCollection, string(syntax.NewTIDFromInteger(uint64(1_000_000+i))), map[string]any{
			"$type": "page.heft.line", "text": "Plank 60s", "date": "2026-12-19", "status": "done", "position": i,
			"updatedAt": "2026-12-19T12:00:00.000Z",
		})
	}

	user.GetJSON("/api/log").AssertOK().AssertJSONCount("lines", 250).AssertJSONPath("lines.249.position", 249)
}

func TestTheLogRejectsMalformedChanges(t *testing.T) {
	client := tests.New(t)
	pds := newFakePDS(t, did)
	user, _ := pds.login(client)

	user.PatchJSON("/api/log", map[string]any{
		"lines":   []any{map[string]any{"key": "not a tid", "date": "19.12.2026", "position": -1, "text": "Bench", "status": "skipped", "updatedAt": "2026-12-19T12:00:00Z"}},
		"deleted": map[string]any{"routines": []string{"../x"}},
	}).AssertUnprocessable().AssertInvalid("lines.0.key", "lines.0.date", "lines.0.position", "lines.0.status", "deleted.routines.0")
}

func TestTheLogSpaceIsCreatedOnceOnly(t *testing.T) {
	client := tests.New(t)
	pds := newFakePDS(t, did)
	pds.login(client)
	pds.spaces = nil

	session, err := services.From(client.Context()).ATProto.ResumeSession(client.Context(), did, "fake")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := atproto.CreateLogSpace(client.Context(), session.APIClient()); err != nil {
			t.Fatal(err)
		}
	}

	if len(pds.spaces) != 1 || pds.spaces[0] != pds.space() {
		t.Errorf("spaces = %v, want only %s", pds.spaces, pds.space())
	}
}

func TestAnEditMadeBeforeADeleteDoesntBringTheRecordBack(t *testing.T) {
	client := tests.New(t)
	pds := newFakePDS(t, did)
	user, _ := pds.login(client)
	pds.put(atproto.LineCollection, "3mabc2222222a", map[string]any{
		"$type": "page.heft.line", "text": "Curl 3x12", "date": "2026-12-19", "status": "done", "position": 0, "updatedAt": "2026-12-19T12:00:00.000Z",
	})
	pds.put(atproto.RoutineCollection, "3mabc2222222r", map[string]any{
		"$type": "page.heft.routine", "title": "Arms", "lines": []string{}, "updatedAt": "2026-12-19T12:00:00.000Z",
	})

	client.TravelTo(time.Date(2026, 12, 19, 13, 0, 0, 0, time.UTC))
	user.PatchJSON("/api/log", map[string]any{"deleted": map[string]any{
		"lines": []string{"3mabc2222222a"}, "routines": []string{"3mabc2222222r"},
	}}).AssertOK().AssertJSON(nothingKept)

	stale := map[string]any{"key": "3mabc2222222a", "date": "2026-12-19", "position": 0, "text": "Curl 3x15", "status": "done", "updatedAt": "2026-12-19T12:59:59Z"}
	staleRoutine := map[string]any{"key": "3mabc2222222r", "title": "Arms day", "lines": []string{}, "updatedAt": "2026-12-19T12:30:00Z"}
	user.PatchJSON("/api/log", map[string]any{"lines": []any{stale}, "routines": []any{staleRoutine}}).
		AssertOK().
		AssertJSON(map[string]any{"lines": []any{}, "routines": []any{}, "deleted": map[string]any{
			"lines": []string{"3mabc2222222a"}, "routines": []string{"3mabc2222222r"},
		}})
	if line, routine := pds.record(atproto.LineCollection, "3mabc2222222a"), pds.record(atproto.RoutineCollection, "3mabc2222222r"); line != nil || routine != nil {
		t.Fatalf("a stale edit brought back a deleted record: line %v, routine %v", line, routine)
	}

	restored := map[string]any{"key": "3mabc2222222a", "date": "2026-12-19", "position": 0, "text": "Curl 3x15", "status": "done", "updatedAt": "2026-12-19T13:00:01Z"}
	user.PatchJSON("/api/log", map[string]any{"lines": []any{restored}}).AssertOK().AssertJSON(nothingKept)
	if text := pds.record(atproto.LineCollection, "3mabc2222222a")["text"]; text != "Curl 3x15" {
		t.Errorf("an edit made after the delete wasn't written: text = %v", text)
	}
}

func TestAFirstUploadReadsTheLogInPagesAndWritesInBatches(t *testing.T) {
	client := tests.New(t)
	pds := newFakePDS(t, did)
	user, _ := pds.login(client)
	for i := range 150 {
		pds.put(atproto.LineCollection, string(syntax.NewTIDFromInteger(uint64(1_000_000+i))), map[string]any{
			"$type": "page.heft.line", "text": "Plank 60s", "date": "2026-12-18", "status": "done", "position": i,
			"updatedAt": "2026-12-18T12:00:00.000Z",
		})
	}

	var lines, routines []any
	for i := range 200 {
		lines = append(lines, map[string]any{
			"key": string(syntax.NewTIDFromInteger(uint64(2_000_000 + i))), "date": "2026-12-19", "position": i, "text": "Squat 3x5x100kg", "status": "done", "updatedAt": "2026-12-19T18:00:00Z",
		})
	}
	for i := range 50 {
		routines = append(routines, map[string]any{
			"key": string(syntax.NewTIDFromInteger(uint64(3_000_000 + i))), "title": "Legs", "lines": []string{"Squat 5x5"}, "updatedAt": "2026-12-19T18:00:00Z",
		})
	}
	user.PatchJSON("/api/log", map[string]any{"lines": lines, "routines": routines}).AssertOK().AssertJSON(nothingKept)

	reads, writes := pds.calls["/xrpc/com.atproto.space.listRecords"], pds.calls["/xrpc/com.atproto.space.applyWrites"]
	if reads != 3 || writes != 2 {
		t.Errorf("the upload made %d listRecords and %d applyWrites calls, want 3 (two pages of lines, one of routines) and 2", reads, writes)
	}
	user.GetJSON("/api/log").AssertOK().AssertJSONCount("lines", 350).AssertJSONCount("routines", 50)
}

func TestASmallPushReadsOnlyTheRecordsItTouches(t *testing.T) {
	client := tests.New(t)
	pds := newFakePDS(t, did)
	user, _ := pds.login(client)
	for i := range 250 {
		pds.put(atproto.LineCollection, string(syntax.NewTIDFromInteger(uint64(1_000_000+i))), map[string]any{
			"$type": "page.heft.line", "text": "Plank 60s", "date": "2026-12-18", "status": "done", "position": i,
			"updatedAt": "2026-12-18T12:00:00.000Z",
		})
	}
	stored, deleted := string(syntax.NewTIDFromInteger(1_000_007)), string(syntax.NewTIDFromInteger(1_000_008))

	user.PatchJSON("/api/log", map[string]any{
		"lines": []any{
			map[string]any{"key": stored, "date": "2026-12-18", "position": 7, "text": "Plank 90s", "status": "done", "updatedAt": "2026-12-19T12:00:00Z"},
			map[string]any{"key": "3mabc2222222a", "date": "2026-12-19", "position": 0, "text": "Curl 3x12", "status": "done", "updatedAt": "2026-12-19T12:00:00Z"},
		},
		"deleted": map[string]any{"lines": []string{deleted}},
	}).AssertOK().AssertJSON(nothingKept)

	if reads, pages := pds.calls["/xrpc/com.atproto.space.getRecord"], pds.calls["/xrpc/com.atproto.space.listRecords"]; reads != 3 || pages != 0 {
		t.Errorf("the push made %d getRecord and %d listRecords calls, want 3 and 0", reads, pages)
	}
	if pds.record(atproto.LineCollection, stored)["text"] != "Plank 90s" || pds.record(atproto.LineCollection, "3mabc2222222a") == nil || pds.record(atproto.LineCollection, deleted) != nil {
		t.Error("the push didn't update, create and delete the records it carried")
	}
}

func TestARateLimitedPushTellsTheWebAppWhenToRetry(t *testing.T) {
	client := tests.New(t)
	pds := newFakePDS(t, did)
	user, _ := pds.login(client)
	client.TravelTo(time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC))
	client.Freeze()
	push := map[string]any{"lines": []any{
		map[string]any{"key": "3mabc2222222a", "date": "2026-12-19", "position": 0, "text": "Curl 3x12", "status": "done", "updatedAt": "2026-12-19T12:00:00Z"},
	}}
	reset := strconv.FormatInt(client.Now().Add(5*time.Minute).Unix(), 10)

	pds.rateLimit = http.Header{"Retry-After": {"120"}, "Ratelimit-Reset": {reset}}
	user.PatchJSON("/api/log", push).
		AssertTooManyRequests().
		AssertHeader("Retry-After", "120").
		AssertJSON(map[string]any{"message": "Your server is limiting how fast Heft can sync. Try again later."})

	pds.rateLimit = http.Header{"Ratelimit-Reset": {reset}}
	user.PatchJSON("/api/log", push).AssertTooManyRequests().AssertHeader("Retry-After", "300")

	pds.rateLimit = http.Header{}
	user.PatchJSON("/api/log", push).AssertTooManyRequests().AssertHeaderMissing("Retry-After")
}

func TestPruningForgetsDeletesAfterHalfAYear(t *testing.T) {
	client := tests.New(t)
	pds := newFakePDS(t, did)
	user, _ := pds.login(client)

	user.PatchJSON("/api/log", map[string]any{"deleted": map[string]any{"lines": []string{"3mabc2222222a"}}}).AssertOK()
	client.Travel(30 * time.Minute)
	user.PatchJSON("/api/log", map[string]any{"deleted": map[string]any{"lines": []string{"3mabc2222222b"}}}).AssertOK()

	client.Travel(180*24*time.Hour - 15*time.Minute)
	if err := atproto.Prune(client.Context()); err != nil {
		t.Fatal(err)
	}

	client.AssertDatabaseMissing("deleted_records", db.Values{"rkey": "3mabc2222222a"})
	client.AssertDatabaseHas("deleted_records", db.Values{"did": did, "collection": atproto.LineCollection, "rkey": "3mabc2222222b"})
}
