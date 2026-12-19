package engine

import "testing"

func TestSuggest(t *testing.T) {
	tests := []struct {
		about string
		name  string
		today string
		past  []string
		rule  Rule
		icon  Icon
		text  string
	}{
		// Double progression: the range's bottom is the fewest reps at the top weight since reaching it; the
		// top is four reps higher, or two for a bottom of five or fewer.
		{"today's sets pick last time's matching set", "Bench press", "Bench press 8x60kg\nSquat 5x100kg\nBench press 8x60kg",
			[]string{"Bench press 8x60kg\nBench press 8x60kg\nBench press 7x60kg"}, RuleReps, IconArrow, "8x60kg"},
		{"all sets at the top add weight and go back to the bottom", "Bench press", "",
			[]string{"Bench press 12x60kg\nBench press 12x60kg\nBench press 12x60kg", "Bench press 10x60kg\nBench press 9x60kg\nBench press 8x60kg", "Bench press 6x57.5kg\nBench press 6x57.5kg"},
			RuleWeight, IconArrow, "8x62.5kg"},
		{"an earlier stint at the same weight does not set the range", "Bench press", "",
			[]string{"Bench press 3x10x60kg", "Bench press 3x9x60kg", "Bench press 6x62.5kg", "Bench press 2x5x60kg"}, RuleReps, IconArrow, "11x60kg"},
		{"a set at the top waits for the others", "Bench press", "",
			[]string{"Bench press 12x60kg\nBench press 11x60kg\nBench press 10x60kg", "Bench press 8x60kg"}, RuleRepeat, IconNone, "12x60kg"},
		{"a set below the top adds a rep", "Bench press", "Bench press 12x60kg",
			[]string{"Bench press 12x60kg\nBench press 11x60kg\nBench press 10x60kg", "Bench press 8x60kg"}, RuleReps, IconArrow, "12x60kg"},
		{"a bottom of five has a top of seven", "Squat", "", []string{"Squat 3x7x100kg", "Squat 3x5x100kg"}, RuleWeight, IconArrow, "5x102.5kg"},
		{"pounds step by 5", "Squat", "", []string{"Squat 3x7x225lb", "Squat 5x225lb"}, RuleWeight, IconArrow, "5x230lb"},
		{"a weight without a unit is kg", "Squat", "", []string{"Squat 3x8x60"}, RuleReps, IconArrow, "9x60kg"},
		{"warm-ups below the top weight repeat", "Bench press", "",
			[]string{"Bench press 10x40kg\nBench press 8x60kg\nBench press 8x60kg"}, RuleRepeat, IconNone, "10x40kg"},
		{"a reps list is one set per number", "Pull ups", "Pull ups 8\nPull ups 8", []string{"Pull ups 8,8,7"}, RuleReps, IconArrow, "8"},

		// Effort: the Epley one-rep max run backwards for the same reps at RPE 8, rounded to the nearest step.
		{"RPE 7 adds weight", "Bench press", "", []string{"Bench press 8x60kg @7"}, RuleEffort, IconArrow, "8x62.5kg"},
		{"RIR 3 is RPE 7", "Bench press", "", []string{"Bench press 8x60kg rir 3"}, RuleEffort, IconArrow, "8x62.5kg"},
		{"RPE 9 repeats rather than dropping weight", "Bench press", "", []string{"Bench press 8x60kg @9"}, RuleRepeat, IconNone, "8x60kg"},
		{"effort in pounds rounds to 5", "Bench press", "", []string{"Bench press 5x200lb @5"}, RuleEffort, IconArrow, "5x215lb"},

		// Without weight.
		{"bodyweight adds a rep", "Push ups", "", []string{"Push ups 20"}, RuleReps, IconArrow, "21"},
		{"a timed strength hold adds 5 s", "Plank", "", []string{"Plank 45s"}, RuleTime, IconArrow, "50s"},
		{"a weight without reps repeats", "Farmers Walk", "", []string{"Farmers Walk 40kg 50m"}, RuleRepeat, IconNone, "40kg 50m"},

		// Categories without progressive overload repeat.
		{"cardio repeats", "Run", "", []string{"Run 5km 25:00"}, RuleRepeat, IconNone, "5km 25min"},
		{"stretching repeats", "Chin To Chest Stretch", "", []string{"Chin To Chest Stretch 30s"}, RuleRepeat, IconNone, "30s"},
		{"cardio repeats reps too", "Rope Jumping", "", []string{"Rope Jumping 100"}, RuleRepeat, IconNone, "100"},

		// Names outside the catalogue progress when they log reps and repeat otherwise.
		{"an unknown lift progresses", "Zercher carry squat", "", []string{"Zercher carry squat 8x60kg"}, RuleReps, IconArrow, "9x60kg"},
		{"an unknown hold repeats", "Hollow hold", "", []string{"Hollow hold 30s"}, RuleRepeat, IconNone, "30s"},

		// History matches the exercise, not the spelling.
		{"catalogue name finds an alias's history", "Barbell Bench Press - Medium Grip", "",
			[]string{"Dumbbell bench press 8x30kg\nbench-press 8x60kg"}, RuleReps, IconArrow, "9x60kg"},
		{"the last session is the newest page with the exercise", "Squat", "",
			[]string{"Bench press 5x80kg", "Squat 5x100kg", "Squat 5x90kg"}, RuleReps, IconArrow, "6x100kg"},
		{"a set done today without history repeats", "Curls", "Curls 10x12kg", nil, RuleRepeat, IconNone, "10x12kg"},

		// First-time estimates: best Epley one-rep max per other exercise from sets of 12 reps or fewer,
		// converted by strength ratio, averaged by muscle overlap, 15% off, eight reps at RPE 8, rounded.
		{"estimate weighs overlapping muscles", "Dumbbell bench press", "Overhead press 5x45kg",
			[]string{"Bench press 5x100kg\nBench press 30x80kg\nBarbell curl 8x50kg"}, RuleEstimate, IconWand, "8x27.5kg"},
		{"estimate uses logged effort", "Dumbbell bench press", "", []string{"Bench press 5x100kg @8"}, RuleEstimate, IconWand, "8x32.5kg"},
		{"estimate keeps the history's unit", "Dumbbell bench press", "", []string{"Bench press 5x225lb"}, RuleEstimate, IconWand, "8x65lb"},
		{"a barbell estimate is at least the bar", "Barbell curl", "", []string{"Curls 8x10kg"}, RuleEstimate, IconWand, "8x20kg"},
		{"no overlapping muscles, no estimate", "Barbell curl", "", []string{"Squat 5x100kg"}, RuleNone, IconNone, ""},
		{"no estimate for bodyweight exercises", "Push ups", "", []string{"Bench press 5x100kg"}, RuleNone, IconNone, ""},
		{"no estimate for names outside the catalogue", "Zercher carry squat", "", []string{"Squat 5x100kg"}, RuleNone, IconNone, ""},
		{"no estimate for cardio", "Run", "", []string{"Squat 5x100kg"}, RuleNone, IconNone, ""},
		{"no history, no suggestion", "Bench press", "", nil, RuleNone, IconNone, ""},
	}
	for _, tt := range tests {
		s := Suggest(tt.name, tt.today, tt.past)
		if s.Rule != tt.rule || s.Icon != tt.icon || s.Text != tt.text {
			t.Errorf("%s: got %v %v %q, want %v %v %q", tt.about, s.Rule, s.Icon, s.Text, tt.rule, tt.icon, tt.text)
		}
		want := Set{}
		if tt.text != "" {
			want = ParseLine("X " + tt.text).Set
		}
		if s.Set != want {
			t.Errorf("%s: set %+v, want %+v", tt.about, s.Set, want)
		}
	}
}

func TestFormat(t *testing.T) {
	for _, s := range []Set{
		{Sets: 1, Reps: 8, Weight: "82.25", Unit: "kg"},
		{Sets: 1, Weight: "60", Unit: "lb"},
		{Sets: 1, Metres: 2125, Seconds: 648},
		{Sets: 1, Metres: 400, Seconds: 3723},
		{Sets: 1, Seconds: 3600},
		{Sets: 1, Seconds: 180},
		{Sets: 1, Reps: 12},
	} {
		if got := ParseLine("X " + format(s)).Set; got != s {
			t.Errorf("format(%+v) = %q reads back as %+v", s, format(s), got)
		}
	}
}
