package engine

import (
	"slices"
	"strconv"
	"testing"
)

func TestParseLine(t *testing.T) {
	tests := []struct {
		text   string
		name   string
		note   string
		tokens []string
		set    Set
	}{
		// The formats a line is written in.
		{"Bench press 8x60kg", "Bench press", "", []string{"reps@12 [8]", "weight@14 [60]kg"}, Set{Sets: 1, Reps: 8, Weight: "60", Unit: "kg"}},
		{"Push ups 20", "Push ups", "", []string{"reps@9 [20]"}, Set{Sets: 1, Reps: 20}},
		{"Plank 45s", "Plank", "", []string{"duration@6 [45]s"}, Set{Sets: 1, Seconds: 45}},
		{"Run 2km 10:48", "Run", "", []string{"distance@4 [2]km", "duration@8 [10:48]"}, Set{Sets: 1, Metres: 2000, Seconds: 648}},
		{"Bench press 8x60kg @8", "Bench press", "", []string{"reps@12 [8]", "weight@14 [60]kg", "effort@19 @[8]"}, Set{Sets: 1, Reps: 8, Weight: "60", Unit: "kg", Effort: "8"}},
		{"Squat 5x100kg @7.5", "Squat", "", []string{"reps@6 [5]", "weight@8 [100]kg", "effort@14 @[7.5]"}, Set{Sets: 1, Reps: 5, Weight: "100", Unit: "kg", Effort: "7.5"}},
		{"Squat 5×100kg", "Squat", "", []string{"reps@6 [5]", "weight@9 [100]kg"}, Set{Sets: 1, Reps: 5, Weight: "100", Unit: "kg"}},
		{"Curl 10x25lbs", "Curl", "", []string{"reps@5 [10]", "weight@8 [25]lbs"}, Set{Sets: 1, Reps: 10, Weight: "25", Unit: "lb"}},
		{"Curl 10 x 25 lb", "Curl", "", []string{"reps@5 [10]", "weight@10 [25] lb"}, Set{Sets: 1, Reps: 10, Weight: "25", Unit: "lb"}},
		{"Squat 5x82.5kg", "Squat", "", []string{"reps@6 [5]", "weight@8 [82.5]kg"}, Set{Sets: 1, Reps: 5, Weight: "82.5", Unit: "kg"}},
		{"Squat 5x82.50kg", "Squat", "", []string{"reps@6 [5]", "weight@8 [82.50]kg"}, Set{Sets: 1, Reps: 5, Weight: "82.50", Unit: "kg"}},
		{"Run 5k", "Run", "", []string{"distance@4 [5]k"}, Set{Sets: 1, Metres: 5000}},
		{"Run 2.5km", "Run", "", []string{"distance@4 [2.5]km"}, Set{Sets: 1, Metres: 2500}},
		{"Row 400m", "Row", "", []string{"distance@4 [400]m"}, Set{Sets: 1, Metres: 400}},
		{"Bike 3min", "Bike", "", []string{"duration@5 [3]min"}, Set{Sets: 1, Seconds: 180}},
		{"Bike 1.5 min", "Bike", "", []string{"duration@5 [1.5] min"}, Set{Sets: 1, Seconds: 90}},
		{"Hike 1h", "Hike", "", []string{"duration@5 [1]h"}, Set{Sets: 1, Seconds: 3600}},
		{"Run 1:02:03", "Run", "", []string{"duration@4 [1:02:03]"}, Set{Sets: 1, Seconds: 3723}},
		{"Bench 60kg x 8", "Bench", "", []string{"weight@6 [60]kg", "reps@13 [8]"}, Set{Sets: 1, Reps: 8, Weight: "60", Unit: "kg"}},
		{"Bench 60kg 8", "Bench", "", []string{"weight@6 [60]kg", "reps@11 [8]"}, Set{Sets: 1, Reps: 8, Weight: "60", Unit: "kg"}},
		{"Bench 60kg", "Bench", "", []string{"weight@6 [60]kg"}, Set{Sets: 1, Weight: "60", Unit: "kg"}},
		{"Bench 8x60kg@8", "Bench", "", []string{"reps@6 [8]", "weight@8 [60]kg", "effort@12 @[8]"}, Set{Sets: 1, Reps: 8, Weight: "60", Unit: "kg", Effort: "8"}},
		{"Squat 5x5 @ 100 kg @8", "Squat", "", []string{"sets@6 [5]", "reps@8 [5]", "weight@12 [100] kg", "effort@19 @[8]"}, Set{Sets: 5, Reps: 5, Weight: "100", Unit: "kg", Effort: "8"}},
		{"Bench 8 @ 60kg", "Bench", "", []string{"reps@6 [8]", "weight@10 [60]kg"}, Set{Sets: 1, Reps: 8, Weight: "60", Unit: "kg"}},
		{"Bench @60kg", "Bench", "", []string{"weight@7 [60]kg"}, Set{Sets: 1, Weight: "60", Unit: "kg"}},
		{"Bench 82,5kg", "Bench", "", []string{"weight@6 [82,5]kg"}, Set{Sets: 1, Weight: "82.5", Unit: "kg"}},
		{"Squat 5x82,5kg", "Squat", "", []string{"reps@6 [5]", "weight@8 [82,5]kg"}, Set{Sets: 1, Reps: 5, Weight: "82.5", Unit: "kg"}},
		{"Run 2,5km", "Run", "", []string{"distance@4 [2,5]km"}, Set{Sets: 1, Metres: 2500}},
		{"Bike 1,5min", "Bike", "", []string{"duration@5 [1,5]min"}, Set{Sets: 1, Seconds: 90}},
		{"Bench 82,5 kg", "Bench", "", []string{"weight@6 [82,5] kg"}, Set{Sets: 1, Weight: "82.5", Unit: "kg"}},
		{"Pull ups 8,8,7 kg", "Pull ups", "kg", []string{"sets@9 []8,8,7", "reps@9 [8]", "reps@11 [8]", "reps@13 [7]"}, Set{Sets: 3, Reps: 8}},
		{"Push ups 8,5", "Push ups", "", []string{"sets@9 []8,5", "reps@9 [8]", "reps@11 [5]"}, Set{Sets: 2, Reps: 8}},
		{"Bankdrücken 8x60kg", "Bankdrücken", "", []string{"reps@13 [8]", "weight@15 [60]kg"}, Set{Sets: 1, Reps: 8, Weight: "60", Unit: "kg"}},

		// Multi-set notation gives a sets token and one set's values.
		{"Squat 3x10", "Squat", "", []string{"sets@6 [3]", "reps@8 [10]"}, Set{Sets: 3, Reps: 10}},
		{"Squat 3x8x60kg", "Squat", "", []string{"sets@6 [3]", "reps@8 [8]", "weight@10 [60]kg"}, Set{Sets: 3, Reps: 8, Weight: "60", Unit: "kg"}},
		{"Squat 3x8x60", "Squat", "", []string{"sets@6 [3]", "reps@8 [8]", "weight@10 [60]"}, Set{Sets: 3, Reps: 8, Weight: "60"}},
		{"Squat 3x10 60kg", "Squat", "", []string{"sets@6 [3]", "reps@8 [10]", "weight@11 [60]kg"}, Set{Sets: 3, Reps: 10, Weight: "60", Unit: "kg"}},
		{"5*10 Squats", "Squats", "", []string{"sets@0 [5]", "reps@2 [10]"}, Set{Sets: 5, Reps: 10}},
		{"Pull ups 8,8,7", "Pull ups", "", []string{"sets@9 []8,8,7", "reps@9 [8]", "reps@11 [8]", "reps@13 [7]"}, Set{Sets: 3, Reps: 8}},
		{"Bench 8,8,7x60kg", "Bench", "", []string{"sets@6 []8,8,7", "reps@6 [8]", "reps@8 [8]", "reps@10 [7]", "weight@12 [60]kg"}, Set{Sets: 3, Reps: 8, Weight: "60", Unit: "kg"}},
		{"Row 8x400m", "Row", "", []string{"sets@4 [8]", "distance@6 [400]m"}, Set{Sets: 8, Metres: 400}},
		{"Plank 3x45s", "Plank", "", []string{"sets@6 [3]", "duration@8 [45]s"}, Set{Sets: 3, Seconds: 45}},
		{"Row 8x400m 1:30", "Row", "", []string{"sets@4 [8]", "distance@6 [400]m", "duration@11 [1:30]"}, Set{Sets: 8, Metres: 400, Seconds: 90}},

		// Lines without numbers keep the whole text as the name.
		{"", "", "", nil, Set{}},
		{"   ", "", "", nil, Set{}},
		{"Bench press", "Bench press", "", nil, Set{}},
		{"  Bench press  ", "Bench press", "", nil, Set{}},

		// Words after the numbers are a note, or the name when nothing comes before the numbers.
		{"Bench 8x60kg felt easy", "Bench", "felt easy", []string{"reps@6 [8]", "weight@8 [60]kg"}, Set{Sets: 1, Reps: 8, Weight: "60", Unit: "kg"}},
		{"Bench 8x60kg, felt easy @9", "Bench", "felt easy @9", []string{"reps@6 [8]", "weight@8 [60]kg"}, Set{Sets: 1, Reps: 8, Weight: "60", Unit: "kg"}},
		{"Push ups 20, 3 left", "Push ups", "3 left", []string{"reps@9 [20]"}, Set{Sets: 1, Reps: 20}},
		{"8x60kg Bench press", "Bench press", "", []string{"reps@0 [8]", "weight@2 [60]kg"}, Set{Sets: 1, Reps: 8, Weight: "60", Unit: "kg"}},
		{"8x60kg", "", "", []string{"reps@0 [8]", "weight@2 [60]kg"}, Set{Sets: 1, Reps: 8, Weight: "60", Unit: "kg"}},
		{"Bench press: 8x60kg", "Bench press", "", []string{"reps@13 [8]", "weight@15 [60]kg"}, Set{Sets: 1, Reps: 8, Weight: "60", Unit: "kg"}},
		{"Push ups 20 reps", "Push ups", "reps", []string{"reps@9 [20]"}, Set{Sets: 1, Reps: 20}},

		// A value written twice ends the numbers; the rest is a note.
		{"Bench 8x60kg 10x60kg", "Bench", "10x60kg", []string{"reps@6 [8]", "weight@8 [60]kg"}, Set{Sets: 1, Reps: 8, Weight: "60", Unit: "kg"}},
		{"Bench 8x60kg @8 @9", "Bench", "@9", []string{"reps@6 [8]", "weight@8 [60]kg", "effort@13 @[8]"}, Set{Sets: 1, Reps: 8, Weight: "60", Unit: "kg", Effort: "8"}},

		// Numbers inside a word are part of the name.
		{"90/90 stretch 60s", "90/90 stretch", "", []string{"duration@14 [60]s"}, Set{Sets: 1, Seconds: 60}},
		{"T2 row 10", "T2 row", "", []string{"reps@7 [10]"}, Set{Sets: 1, Reps: 10}},

		// An unknown unit glued to a number makes the word text; with a space it is a note.
		{"Run 5mi", "Run 5mi", "", nil, Set{}},
		{"Run 5 mi", "Run", "mi", []string{"reps@4 [5]"}, Set{Sets: 1, Reps: 5}},
		{"Bench 8x60kgs", "Bench", "", []string{"reps@6 [8]", "weight@8 [60]kgs"}, Set{Sets: 1, Reps: 8, Weight: "60", Unit: "kg"}},

		// Values that cannot be whole numbers where one is needed are text.
		{"Push ups 8.5", "Push ups 8.5", "", nil, Set{}},
		{"Plank 45.5s", "Plank 45.5s", "", nil, Set{}},
		{"Run 10:75", "Run 10:75", "", nil, Set{}},
		{"Squat 0x10", "Squat 0x10", "", nil, Set{}},
		{"Plank 45,5s", "Plank 45,5s", "", nil, Set{}},
		{"Push ups 99999999999", "Push ups 99999999999", "", nil, Set{}},
		{"Bench 8x60kg @10.5", "Bench", "@10.5", []string{"reps@6 [8]", "weight@8 [60]kg"}, Set{Sets: 1, Reps: 8, Weight: "60", Unit: "kg"}},
		{"Bench 8x60kg @0.5", "Bench", "@0.5", []string{"reps@6 [8]", "weight@8 [60]kg"}, Set{Sets: 1, Reps: 8, Weight: "60", Unit: "kg"}},
		{"Bench 8x60kg @10", "Bench", "", []string{"reps@6 [8]", "weight@8 [60]kg", "effort@13 @[10]"}, Set{Sets: 1, Reps: 8, Weight: "60", Unit: "kg", Effort: "10"}},

		// Effort is only written with @; a keyword such as rpe or rir is a note.
		{"Squat 5x100kg rir 2", "Squat", "rir 2", []string{"reps@6 [5]", "weight@8 [100]kg"}, Set{Sets: 1, Reps: 5, Weight: "100", Unit: "kg"}},
		{"Squat 5x100kg rpe 8", "Squat", "rpe 8", []string{"reps@6 [5]", "weight@8 [100]kg"}, Set{Sets: 1, Reps: 5, Weight: "100", Unit: "kg"}},

		// A shape that does not fit keeps its longest fitting start.
		{"Bench 60kg x 40kg", "Bench", "x 40kg", []string{"weight@6 [60]kg"}, Set{Sets: 1, Weight: "60", Unit: "kg"}},
		{"Squat 3x8x60kgx2", "Squat 3x8x60kgx2", "", nil, Set{}},
		{"Bench 8 x", "Bench", "x", []string{"reps@6 [8]"}, Set{Sets: 1, Reps: 8}},
		{"Bench 8x60kg @8min", "Bench", "@8min", []string{"reps@6 [8]", "weight@8 [60]kg"}, Set{Sets: 1, Reps: 8, Weight: "60", Unit: "kg"}},
	}
	for _, tt := range tests {
		l := ParseLine(tt.text)
		if l.Name != tt.name || l.Note != tt.note {
			t.Errorf("ParseLine(%q) name %q note %q, want %q and %q", tt.text, l.Name, l.Note, tt.name, tt.note)
		}
		if got := tt.text[l.NameSpan.Start:l.NameSpan.End]; got != l.Name {
			t.Errorf("ParseLine(%q) name span covers %q, want %q", tt.text, got, l.Name)
		}
		if got := tt.text[l.NoteSpan.Start:l.NoteSpan.End]; got != l.Note {
			t.Errorf("ParseLine(%q) note span covers %q, want %q", tt.text, got, l.Note)
		}
		var tokens []string
		for _, tok := range l.Tokens {
			tokens = append(tokens, render(tt.text, tok))
		}
		if !slices.Equal(tokens, tt.tokens) {
			t.Errorf("ParseLine(%q) tokens %q, want %q", tt.text, tokens, tt.tokens)
		}
		if l.Set != tt.set {
			t.Errorf("ParseLine(%q) set %+v, want %+v", tt.text, l.Set, tt.set)
		}
	}
}

// render shows a token as kind@start followed by its text, with the number in brackets.
func render(text string, t Token) string {
	return t.Kind.String() + "@" + strconv.Itoa(t.Span.Start) + " " +
		text[t.Span.Start:t.Number.Start] + "[" + text[t.Number.Start:t.Number.End] + "]" + text[t.Number.End:t.Span.End]
}

// The editor adjusts a number by replacing its text in place; the line must read the same apart from it.
func TestReplaceNumber(t *testing.T) {
	text := "Squat 3x8x82.5kg @8"
	l := ParseLine(text)
	w := l.Tokens[2].Number
	l = ParseLine(text[:w.Start] + "85" + text[w.End:])
	if l.Set != (Set{Sets: 3, Reps: 8, Weight: "85", Unit: "kg", Effort: "8"}) {
		t.Errorf("after replacing the weight, set %+v", l.Set)
	}
}
