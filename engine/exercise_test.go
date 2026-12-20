package engine

import (
	"slices"
	"testing"
)

func TestLookup(t *testing.T) {
	tests := []struct{ name, want string }{
		{"Bench press", "Barbell Bench Press - Medium Grip"},
		{"bench-press", "Barbell Bench Press - Medium Grip"},
		{"Barbell Bench Press", "Barbell Bench Press - Medium Grip"},
		{"Pull-ups", "Pullups"},
		{"squats", "Barbell Squat"},
		{"Dumbbell bench press", "Dumbbell Bench Press"},
		// A full catalogue name wins over another entry's short name.
		{"Triceps pushdown", "Triceps Pushdown"},
		{"Running", "Running, Outdoor"},
		// Aliases and short names of one exercise must agree, or its history splits.
		{"Run", "Running, Outdoor"},
		{"Swimming", "Swimming, Freestyle"},
		{"Bankdrücken", ""},
		{"", ""},
	}
	for _, tt := range tests {
		e, ok := Lookup(tt.name)
		if e.Name != tt.want || ok != (tt.want != "") {
			t.Errorf("Lookup(%q) = %q, %v, want %q", tt.name, e.Name, ok, tt.want)
		}
	}
	for _, a := range aliases {
		if e, ok := Lookup(a.name); !ok || e.Name != a.exercise {
			t.Errorf("alias %q finds %q, want catalogue exercise %q", a.name, e.Name, a.exercise)
		}
	}
	for _, m := range measuredRatios {
		if e, ok := Lookup(m.name); !ok || e.Name != m.name {
			t.Errorf("measured ratio for %q matches no catalogue exercise", m.name)
		}
	}
}

func TestSuggestNames(t *testing.T) {
	tests := []struct {
		prefix string
		want   []string
	}{
		{"bench", []string{"Bench press", "Bench Dips", "Bench Jump", "Bench Sprint", "Incline bench press"}},
		{"ROW", []string{"Rowing", "Cable row", "Barbell row", "Dumbbell row", "Sled Row"}},
		{"pull u", []string{"Pull ups", "V-Bar Pullup", "Scapular Pull-Up", "Weighted Pull Ups", "Band Assisted Pull-Up"}},
		{"sit", []string{"Sit-Up", "Sit Squats", "Frog Sit-Ups", "Janda Sit-Up", "Press Sit-Up"}},
		{"", nil},
	}
	for _, tt := range tests {
		if got := SuggestNames(tt.prefix, 5); !slices.Equal(got, tt.want) {
			t.Errorf("SuggestNames(%q, 5) = %q, want %q", tt.prefix, got, tt.want)
		}
	}
	for c := byte('a'); c <= 'z'; c++ {
		for _, name := range SuggestNames(string(c), len(catalogue)) {
			if hasDigit(name) || words(name) > maxShortWords {
				t.Errorf("SuggestNames(%q) offers %q, which is not short", string(c), name)
			}
			if _, ok := Lookup(name); !ok {
				t.Errorf("SuggestNames(%q) offers %q, which Lookup does not find", string(c), name)
			}
		}
	}
}
