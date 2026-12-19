package feature_test

import (
	"fmt"
	"testing"

	"github.com/bluesky-social/indigo/atproto/syntax"

	"app/atproto"
	"app/services"
	"app/tests"
)

const did = "did:plc:heftfeaturetest"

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
	}
	user.PatchJSON("/api/log", map[string]any{"lines": lines}).
		AssertOK().
		AssertJSON(map[string]any{"lines": []any{}, "routines": []any{}})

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

	user.GetJSON("/api/log").
		AssertOK().
		AssertJSONCount("lines", 4).
		AssertJSONPath("lines.0", lines[3]).
		AssertJSONPath("lines.1", lines[0]).
		AssertJSONPath("lines.2", lines[1]).
		AssertJSONPath("lines.3", lines[2]).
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
		AssertJSON(map[string]any{"lines": []any{}, "routines": []any{}})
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
