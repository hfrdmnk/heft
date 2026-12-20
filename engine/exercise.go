package engine

//go:generate go run ./cmd/catalogue

// Exercise is a catalogue entry. The catalogue is free-exercise-db (public domain) pinned at commit a304abf
// from December 2026, and cmd/catalogue/exercises.ndjson is the copy we maintain from there.
type Exercise struct {
	Name      string
	Category  Category
	Primary   Muscles
	Secondary Muscles
	Equipment Equipment
	// Compound is free-exercise-db's mechanic. It sets how much an exercise moves relative to others that
	// train the same muscle when no measured strength ratio exists.
	Compound bool
}

type Category uint8

const (
	Strength Category = iota + 1
	Powerlifting
	OlympicWeightlifting
	Strongman
	Plyometrics
	Cardio
	Stretching
)

var categoryNames = [...]string{"", "strength", "powerlifting", "olympic weightlifting", "strongman", "plyometrics", "cardio", "stretching"}

func (c Category) String() string { return categoryNames[c] }

// Progressive reports whether the category trains for progressive overload. Other exercises, such as runs
// and stretches, repeat what was done last time.
func (c Category) Progressive() bool { return c >= Strength && c <= Strongman }

// Muscles is a set of muscles.
type Muscles uint32

const (
	Abdominals Muscles = 1 << iota
	Abductors
	Adductors
	Biceps
	Calves
	Chest
	Forearms
	Glutes
	Hamstrings
	Lats
	LowerBack
	MiddleBack
	Neck
	Quadriceps
	Shoulders
	Traps
	Triceps
)

var muscleNames = [...]string{"abdominals", "abductors", "adductors", "biceps", "calves", "chest", "forearms", "glutes", "hamstrings", "lats", "lower back", "middle back", "neck", "quadriceps", "shoulders", "traps", "triceps"}

// Names returns the muscles' names in alphabetical order.
func (m Muscles) Names() []string {
	var names []string
	for i, name := range muscleNames {
		if m&(1<<i) != 0 {
			names = append(names, name)
		}
	}
	return names
}

type Equipment uint8

const (
	Barbell Equipment = iota + 1
	EZCurlBar
	Dumbbell
	Kettlebells
	Cable
	Machine
	BodyOnly
	Bands
	ExerciseBall
	FoamRoll
	MedicineBall
	OtherEquipment
)

var equipmentNames = [...]string{"", "barbell", "e-z curl bar", "dumbbell", "kettlebells", "cable", "machine", "body only", "bands", "exercise ball", "foam roll", "medicine ball", "other"}

func (e Equipment) String() string { return equipmentNames[e] }

// aliases are short names for common exercises, whose catalogue names are verbose. They come before
// catalogue names in name suggestions.
var aliases = [...]struct{ name, exercise string }{
	{"Bench press", "Barbell Bench Press - Medium Grip"},
	{"Incline bench press", "Barbell Incline Bench Press - Medium Grip"},
	{"Squat", "Barbell Squat"},
	{"Back squat", "Barbell Squat"},
	{"Front squat", "Front Squat (Clean Grip)"},
	{"Deadlift", "Barbell Deadlift"},
	{"RDL", "Romanian Deadlift"},
	{"Overhead press", "Standing Military Press"},
	{"OHP", "Standing Military Press"},
	{"Military press", "Standing Military Press"},
	{"Shoulder press", "Dumbbell Shoulder Press"},
	{"Pull ups", "Pullups"},
	{"Chin ups", "Chin-Up"},
	{"Push ups", "Pushups"},
	{"Dips", "Dips - Triceps Version"},
	{"Barbell row", "Bent Over Barbell Row"},
	{"Dumbbell row", "One-Arm Dumbbell Row"},
	{"Cable row", "Seated Cable Rows"},
	{"Lat pulldown", "Wide-Grip Lat Pulldown"},
	{"Curls", "Dumbbell Bicep Curl"},
	{"Bicep curls", "Dumbbell Bicep Curl"},
	{"Tricep pushdown", "Triceps Pushdown"},
	{"Skull crushers", "EZ-Bar Skullcrusher"},
	{"Lateral raise", "Side Lateral Raise"},
	{"Leg curl", "Lying Leg Curls"},
	{"Leg extension", "Leg Extensions"},
	{"Hip thrust", "Barbell Hip Thrust"},
	{"Lunges", "Dumbbell Lunges"},
	{"Calf raise", "Standing Calf Raises"},
	{"Shrugs", "Barbell Shrug"},
	{"Plank", "Plank"},
	{"Crunches", "Crunches"},
	{"Kettlebell swing", "One-Arm Kettlebell Swings"},
	{"Run", "Running, Outdoor"},
	{"Walk", "Walking, Outdoor"},
	{"Bike", "Bicycling"},
	{"Rowing", "Rowing, Stationary"},
	{"Swimming", "Swimming, Freestyle"},
	{"Jump rope", "Rope Jumping"},
}

// index maps a name's key to its catalogue position. Built on first use, it holds full catalogue names, then
// aliases, then short names, each without replacing a key an earlier kind claimed.
var index map[string]int

func lookupIndex(name string) int {
	if index == nil {
		index = make(map[string]int, 2*len(catalogue))
		for i, e := range catalogue {
			claim(e.Name, i)
		}
		for _, a := range aliases {
			claim(a.name, index[key(a.exercise)])
		}
		for i, e := range catalogue {
			claim(shortName(e.Name), i)
		}
	}
	if i, ok := index[key(name)]; ok {
		return i
	}
	return -1
}

func claim(name string, i int) {
	if k := key(name); k != "" {
		if _, ok := index[k]; !ok {
			index[k] = i
		}
	}
}

// Lookup finds the catalogue exercise a name refers to: its catalogue name, an alias or a short name, in
// any case and with any spacing, hyphens or plural s.
func Lookup(name string) (Exercise, bool) {
	if i := lookupIndex(name); i >= 0 {
		return catalogue[i], true
	}
	return Exercise{}, false
}

// key folds a name for comparison: ASCII letters in lower case, other punctuation and spaces dropped, and a
// final s removed so plurals match.
func key(name string) string {
	k := fold(name)
	if len(k) > 0 && k[len(k)-1] == 's' {
		k = k[:len(k)-1]
	}
	return k
}

// shortName drops the qualifier from a catalogue name: "Barbell Bench Press - Medium Grip" becomes
// "Barbell Bench Press", "Front Squat (Clean Grip)" becomes "Front Squat" and "Running, Treadmill" becomes
// "Running".
func shortName(name string) string {
	end := len(name)
	for i := 0; i < end; i++ {
		if name[i] == '(' || name[i] == ',' || name[i] == '-' && i > 0 && name[i-1] == ' ' {
			end = i
		}
	}
	for end > 0 && name[end-1] == ' ' {
		end--
	}
	return name[:end]
}

const maxShortWords = 3

// SuggestNames returns up to limit exercise names that start with prefix, or that have a word starting with
// it, ignoring case and punctuation. It offers aliases and catalogue names cut to their short form, leaving
// out names longer than three words and names with digits, which a line would read as numbers. Names that
// start with prefix come first; within each, aliases come before catalogue names, and shorter names first.
func SuggestNames(prefix string, limit int) []string {
	p := fold(prefix)
	if p == "" || limit <= 0 {
		return nil
	}
	var names []string
	for rank := 0; rank < 2; rank++ {
		for _, c := range nameCandidates() {
			if len(names) == limit {
				return names
			}
			if c.rank(p) == rank {
				names = append(names, c.name)
			}
		}
	}
	return names
}

// candidate is a name SuggestNames offers, folded, with where each later word starts in the folded name.
type candidate struct {
	name, folded string
	words        []int
}

// candidates holds every name SuggestNames offers in the order it offers them, built on first use.
var candidates []candidate

// rank is 0 when the folded prefix p starts the name, 1 when it starts a later word, and -1 otherwise.
func (c candidate) rank(p string) int {
	if hasPrefix(c.folded, p) {
		return 0
	}
	for _, w := range c.words {
		if hasPrefix(c.folded[w:], p) {
			return 1
		}
	}
	return -1
}

func nameCandidates() []candidate {
	if candidates != nil {
		return candidates
	}
	seen := map[string]bool{}
	var group []candidate
	add := func(name string) {
		k := key(name)
		if seen[k] {
			return
		}
		seen[k] = true
		c := candidate{name: name, folded: fold(name)}
		n := 0
		for i := 0; i < len(name); i++ {
			if i > 0 && (name[i-1] == ' ' || name[i-1] == '-') && n > 0 {
				c.words = append(c.words, n)
			}
			n += len(fold(name[i : i+1]))
		}
		group = append(group, c)
	}
	sorted := func() {
		// Insertion sort keeps the sort package out of the WebAssembly build.
		for i := 1; i < len(group); i++ {
			for j := i; j > 0 && shorter(group[j], group[j-1]); j-- {
				group[j], group[j-1] = group[j-1], group[j]
			}
		}
		candidates = append(candidates, group...)
		group = nil
	}
	for _, a := range aliases {
		add(a.name)
	}
	sorted()
	for _, e := range catalogue {
		if s := shortName(e.Name); words(s) <= maxShortWords && !hasDigit(s) {
			add(s)
		}
	}
	sorted()
	return candidates
}

func shorter(a, b candidate) bool {
	if len(a.name) != len(b.name) {
		return len(a.name) < len(b.name)
	}
	return a.folded < b.folded
}

// fold keeps letters, digits and non-ASCII bytes, with ASCII letters in lower case. Unlike key it keeps a
// final s, so a typed prefix such as "press" still matches "Press".
func fold(s string) string {
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z':
			b = append(b, c+'a'-'A')
		case c >= 'a' && c <= 'z' || isDigit(c) || c >= 0x80:
			b = append(b, c)
		}
	}
	return string(b)
}

func hasPrefix(s, prefix string) bool { return len(s) >= len(prefix) && s[:len(prefix)] == prefix }

func words(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] != ' ' && (i == 0 || s[i-1] == ' ') {
			n++
		}
	}
	return n
}

func hasDigit(s string) bool {
	for i := 0; i < len(s); i++ {
		if isDigit(s[i]) {
			return true
		}
	}
	return false
}
