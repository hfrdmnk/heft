package engine

import (
	"math/bits"
	"strconv"
)

// Icon is the mark the editor shows next to a suggestion.
type Icon uint8

const (
	IconNone Icon = iota
	// IconArrow marks a suggestion that asks for more than last time.
	IconArrow
	// IconWand marks a first-time suggestion the engine estimated from other exercises.
	IconWand
)

var iconNames = [...]string{"", "arrow", "wand"}

func (i Icon) String() string { return iconNames[i] }

// Rule says how a suggestion was decided, so the editor can explain it.
type Rule uint8

const (
	// RuleNone means there is nothing to suggest.
	RuleNone Rule = iota
	// RuleRepeat repeats the set from last time.
	RuleRepeat
	// RuleReps adds a rep: double progression below the top of the range, or a bodyweight exercise.
	RuleReps
	// RuleWeight adds a weight step and goes back to the bottom of the rep range.
	RuleWeight
	// RuleTime adds five seconds to a timed strength hold, such as a plank.
	RuleTime
	// RuleEffort sets the weight for the same reps at RPE 8 from last time's effort.
	RuleEffort
	// RuleEstimate estimates a first weight from other exercises that train the same muscles.
	RuleEstimate
)

var ruleNames = [...]string{"", "repeat", "reps", "weight", "time", "effort", "estimate"}

func (r Rule) String() string { return ruleNames[r] }

// Suggestion is what to do in the next set of an exercise.
type Suggestion struct {
	Rule Rule
	Icon Icon
	// Set holds one set's values, without effort; it is zero for RuleNone.
	Set Set
	// Text writes Set's numbers the way a line does, such as "8x62.5kg" or "2km 10:48".
	Text string
}

const (
	// targetRIR is the reps in reserve effort-based weights aim for: RPE 8.
	targetRIR = 2
	// maxEstimateReps is the most reps a set may have to estimate a one-rep max from.
	maxEstimateReps = 12
	// firstReps is the rep target of a first-time estimate.
	firstReps = 8
	// firstDiscountPercent is taken off a first-time estimate.
	firstDiscountPercent = 15
	timeStep             = 5
	lbToKg               = 0.45359237
)

// Suggest suggests the next set of the exercise called name. today is today's page so far, without the line
// being suggested; past holds earlier pages, newest first. Each page is its lines separated by newlines.
//
// Today's sets of the exercise pick the matching set of the last session it appears in, which the exercise's
// rule then progresses. With no earlier session, a set already done today repeats, and otherwise a strength
// exercise estimates its first weight from the other exercises in today and past.
func Suggest(name, today string, past []string) Suggestion {
	id := identify(name)
	earlier := sets(today, id)
	var sessions [][]done
	for _, page := range past {
		if s := sets(page, id); len(s) > 0 {
			sessions = append(sessions, s)
		}
	}
	if len(sessions) == 0 {
		if len(earlier) > 0 {
			return repeat(earlier[len(earlier)-1])
		}
		return estimate(id, today, past)
	}

	last := sessions[0]
	ref := last[min(len(earlier), len(last)-1)]
	progressive := ref.reps > 0
	if id.index >= 0 {
		progressive = catalogue[id.index].Category.Progressive()
	}
	switch {
	case !progressive:
		return repeat(ref)
	case ref.reps > 0 && ref.weighted && ref.effort:
		return byEffort(ref)
	case ref.reps > 0 && ref.weighted:
		return doubleProgression(sessions, ref)
	case ref.reps > 0 && ref.seconds == 0 && ref.metres == 0:
		ref.reps++
		return suggestion(RuleReps, IconArrow, ref)
	case ref.reps == 0 && !ref.weighted && ref.seconds > 0 && ref.metres == 0:
		ref.seconds += timeStep
		return suggestion(RuleTime, IconArrow, ref)
	}
	return repeat(ref)
}

// doubleProgression adds a rep to each set at last session's top weight until every one reaches the top of
// the range, then adds a weight step and goes back to the bottom. The bottom is the fewest reps done at the
// top weight since it was first reached; the range spans two reps above a bottom of five or fewer, and four
// above any other. Sets below the top weight, such as warm-ups, repeat.
func doubleProgression(sessions [][]done, ref done) Suggestion {
	top := topWeight(sessions[0], ref.unit)
	if ref.weight < top {
		return repeat(ref)
	}
	bottom := ref.reps
	for _, s := range sessions {
		if topWeight(s, ref.unit) != top {
			break
		}
		for _, d := range s {
			if d.weighted && d.unit == ref.unit && d.weight == top && d.reps > 0 {
				bottom = min(bottom, d.reps)
			}
		}
	}
	high := bottom + 4
	if bottom <= 5 {
		high = bottom + 2
	}
	reached := true
	for _, d := range sessions[0] {
		if d.weighted && d.unit == ref.unit && d.weight == top && d.reps < high {
			reached = false
		}
	}
	switch {
	case reached:
		ref.weight, ref.reps = top+step(ref.unit), bottom
		return suggestion(RuleWeight, IconArrow, ref)
	case ref.reps >= high:
		return repeat(ref)
	}
	ref.reps++
	return suggestion(RuleReps, IconArrow, ref)
}

func topWeight(session []done, unit string) int {
	top := -1
	for _, d := range session {
		if d.weighted && d.unit == unit && d.reps > 0 {
			top = max(top, d.weight)
		}
	}
	return top
}

// byEffort estimates the one-rep max from last time's reps, weight and effort with the Epley formula, and
// runs it backwards for the same reps at RPE 8. It never suggests less than last time; a harder set repeats.
func byEffort(ref done) Suggestion {
	e1 := float64(ref.weight) * (1 + (float64(ref.reps)+float64(ref.rir)/100)/30)
	w := roundTo(e1/(1+float64(ref.reps+targetRIR)/30), step(ref.unit))
	if w <= ref.weight {
		return repeat(ref)
	}
	ref.weight = w
	return suggestion(RuleEffort, IconArrow, ref)
}

// estimate suggests a first weight for a catalogue strength exercise from "potential per muscle":
//  1. the best one-rep max of every other catalogue exercise in the history, by the Epley formula from sets
//     of twelve reps or fewer,
//  2. converted to this exercise through the strength ratio between the two,
//  3. averaged with weights for how much their muscles overlap,
//  4. with 15% off for a first attempt and run backwards for eight reps at RPE 8,
//  5. rounded to the weight step, and to at least the empty bar for barbell exercises.
func estimate(id exerciseID, today string, past []string) Suggestion {
	if id.index < 0 {
		return Suggestion{}
	}
	x := catalogue[id.index]
	rx := ratio(x)
	if !x.Category.Progressive() || rx == 0 {
		return Suggestion{}
	}
	type source struct {
		id int
		e1 float64
	}
	var sources []source
	unit := ""
	for _, page := range append([]string{today}, past...) {
		forEachSet(page, func(y exerciseID, d done) {
			if !d.weighted {
				return
			}
			if unit == "" {
				unit = d.unit
			}
			if y.index < 0 || d.reps < 1 || d.reps > maxEstimateReps {
				return
			}
			kg := float64(d.weight) / 100
			if d.unit == "lb" {
				kg *= lbToKg
			}
			e1 := kg * (1 + (float64(d.reps)+float64(d.rir)/100)/30)
			for i := range sources {
				if sources[i].id == y.index {
					sources[i].e1 = max(sources[i].e1, e1)
					return
				}
			}
			sources = append(sources, source{y.index, e1})
		})
	}
	var sum, weights float64
	for _, s := range sources {
		y := catalogue[s.id]
		ry := ratio(y)
		w := float64(overlap(x, y))
		if ry == 0 || w == 0 {
			continue
		}
		sum += w * s.e1 * rx / ry
		weights += w
	}
	if weights == 0 {
		return Suggestion{}
	}
	kg := sum / weights * (100 - firstDiscountPercent) / 100 / (1 + float64(firstReps+targetRIR)/30)
	if unit == "lb" {
		kg /= lbToKg
	}
	d := done{reps: firstReps, weighted: true, unit: unit, weight: roundTo(kg*100, step(unit))}
	if x.Equipment == Barbell {
		d.weight = max(d.weight, bar(unit))
	}
	if d.weight <= 0 {
		return Suggestion{}
	}
	return suggestion(RuleEstimate, IconWand, d)
}

// overlap scores how much two exercises train the same muscles: two for each shared primary muscle and one
// for each primary muscle of one that the other trains as a secondary.
func overlap(x, y Exercise) int {
	return 2*bits.OnesCount32(uint32(x.Primary&y.Primary)) +
		bits.OnesCount32(uint32(x.Primary&y.Secondary)) + bits.OnesCount32(uint32(x.Secondary&y.Primary))
}

// measuredRatios are intermediate male one-rep maxes in lb from Strength Level's community standards
// (strengthlevel.com, December 2026). Only their ratios matter. Dumbbell weights are per dumbbell.
var measuredRatios = [...]struct {
	name string
	lb   float64
}{
	{"Barbell Bench Press - Medium Grip", 212},
	{"Barbell Incline Bench Press - Medium Grip", 190},
	{"Barbell Squat", 289},
	{"Front Squat (Clean Grip)", 231},
	{"Barbell Deadlift", 340},
	{"Romanian Deadlift", 270},
	{"Standing Military Press", 137},
	{"Machine Shoulder (Military) Press", 162},
	{"Bent Over Barbell Row", 192},
	{"Seated Cable Rows", 186},
	{"One-Arm Dumbbell Row", 91},
	{"Wide-Grip Lat Pulldown", 180},
	{"Barbell Curl", 99},
	{"Preacher Curl", 96},
	{"Dumbbell Bicep Curl", 46},
	{"Hammer Curls", 50},
	{"Dumbbell Bench Press", 85},
	{"Dumbbell Flyes", 50},
	{"Dumbbell Shoulder Press", 67},
	{"Side Lateral Raise", 35},
	{"Face Pull", 100},
	{"Triceps Pushdown", 119},
	{"EZ-Bar Skullcrusher", 92},
	{"Leg Press", 500},
	{"Leg Extensions", 219},
	{"Lying Leg Curls", 140},
	{"Seated Leg Curl", 176},
	{"Barbell Hip Thrust", 309},
	{"Barbell Lunge", 178},
	{"Dumbbell Lunges", 63},
	{"Goblet Squat", 88},
	{"Standing Calf Raises", 302},
	{"Seated Calf Raise", 200},
	{"Dumbbell Shrug", 93},
	{"Power Clean", 193},
}

// muscleRatios stand in for exercises without a measured ratio: a barbell lift's one-rep max in lb for each
// primary muscle, isolation then compound, in the order of the Muscles constants. Most are measured lifts
// above scaled to a barbell; abdominals, abductors, adductors, forearms, neck and the isolation values for
// glutes, lats, lower back and middle back are guesses.
var muscleRatios = [...][2]float64{
	{100, 100}, // abdominals
	{125, 125}, // abductors
	{125, 125}, // adductors
	{99, 99},   // biceps: barbell curl
	{250, 250}, // calves: standing calf raise
	{100, 212}, // chest: dumbbell fly, bench press
	{70, 99},   // forearms
	{150, 309}, // glutes: hip thrust
	{150, 270}, // hamstrings: seated leg curl, Romanian deadlift
	{100, 180}, // lats: lat pulldown
	{150, 340}, // lower back: deadlift
	{100, 192}, // middle back: barbell row
	{50, 50},   // neck
	{180, 289}, // quadriceps: leg extension, squat
	{75, 137},  // shoulders: lateral raise, overhead press
	{200, 200}, // traps: shrug
	{92, 180},  // triceps: skull crusher, 85% of bench press
}

// equipmentRatios scale muscleRatios from a barbell to other equipment, from the measured pairs above: a
// dumbbell moves about 45% of the barbell lift, a machine about 120%. Equipment without a factor, such as
// bands or body only, gets no estimate.
var equipmentRatios = [...]float64{
	Barbell:     1,
	EZCurlBar:   1,
	Dumbbell:    0.45,
	Kettlebells: 0.45,
	Cable:       1,
	Machine:     1.2,
}

func ratio(e Exercise) float64 {
	for _, m := range measuredRatios {
		if m.name == e.Name {
			return m.lb
		}
	}
	if e.Primary == 0 || int(e.Equipment) >= len(equipmentRatios) {
		return 0
	}
	mechanic := 0
	if e.Compound {
		mechanic = 1
	}
	return muscleRatios[bits.TrailingZeros32(uint32(e.Primary))][mechanic] * equipmentRatios[e.Equipment]
}

// done is one set as logged, with weight in hundredths and effort as reps in reserve in hundredths.
type done struct {
	reps, weight    int
	weighted        bool
	unit            string
	seconds, metres int
	rir             int
	effort          bool
}

// exerciseID names an exercise: its catalogue position, or -1 and the name's key for names outside the
// catalogue.
type exerciseID struct {
	index int
	key   string
}

func identify(name string) exerciseID {
	if i := lookupIndex(name); i >= 0 {
		return exerciseID{index: i}
	}
	return exerciseID{index: -1, key: key(name)}
}

// sets returns the sets of an exercise logged on a page, in order.
func sets(page string, id exerciseID) []done {
	var out []done
	forEachSet(page, func(y exerciseID, d done) {
		if y == id {
			out = append(out, d)
		}
	})
	return out
}

// forEachSet calls f with every set on a page's named lines. A multi-set line such as 3x8x60kg gives each of
// its sets, and a weight without a unit counts as kg.
func forEachSet(page string, f func(exerciseID, done)) {
	for start := 0; start < len(page); {
		end := start
		for end < len(page) && page[end] != '\n' {
			end++
		}
		text := page[start:end]
		start = end + 1
		l := ParseLine(text)
		s := l.Set
		if s.Sets == 0 || l.Name == "" {
			continue
		}
		d := done{reps: s.Reps, unit: s.Unit, seconds: s.Seconds, metres: s.Metres}
		if w, ok := whole(s.Weight, 100); ok && s.Weight != "" {
			d.weight, d.weighted = w, true
			if d.unit == "" {
				d.unit = "kg"
			}
		}
		if e, ok := whole(s.Effort, 100); ok && s.Effort != "" {
			d.rir, d.effort = e, true
			if s.EffortScale == "rpe" {
				d.rir = max(1000-e, 0)
			}
		}
		id := identify(l.Name)
		var list []int
		for _, t := range l.Tokens {
			if t.Kind == Sets && t.Number.Start == t.Number.End {
				list = []int{}
			}
			if t.Kind == Reps && list != nil {
				r, _ := whole(text[t.Number.Start:t.Number.End], 1)
				list = append(list, r)
			}
		}
		if list == nil {
			for range s.Sets {
				f(id, d)
			}
			continue
		}
		for _, r := range list {
			d.reps = r
			f(id, d)
		}
	}
}

func suggestion(rule Rule, icon Icon, d done) Suggestion {
	s := Set{Sets: 1, Reps: d.reps, Seconds: d.seconds, Metres: d.metres}
	if d.weighted {
		s.Weight, s.Unit = decimal(d.weight, 2), d.unit
	}
	return Suggestion{Rule: rule, Icon: icon, Set: s, Text: format(s)}
}

func repeat(d done) Suggestion { return suggestion(RuleRepeat, IconNone, d) }

// format writes a set's numbers the way ParseLine reads them back.
func format(s Set) string {
	var b []byte
	add := func(part string) {
		if len(b) > 0 {
			b = append(b, ' ')
		}
		b = append(b, part...)
	}
	switch {
	case s.Reps > 0 && s.Weight != "":
		add(strconv.Itoa(s.Reps) + "x" + s.Weight + s.Unit)
	case s.Reps > 0:
		add(strconv.Itoa(s.Reps))
	case s.Weight != "":
		add(s.Weight + s.Unit)
	}
	switch m := s.Metres; {
	case m == 0:
	case m < 1000:
		add(strconv.Itoa(m) + "m")
	default:
		add(decimal(m, 3) + "km")
	}
	switch t := s.Seconds; {
	case t == 0:
	case t < 60:
		add(strconv.Itoa(t) + "s")
	case t%3600 == 0:
		add(strconv.Itoa(t/3600) + "h")
	case t%60 == 0 && t < 3600:
		add(strconv.Itoa(t/60) + "min")
	case t < 3600:
		add(strconv.Itoa(t/60) + ":" + twoDigits(t%60))
	default:
		add(strconv.Itoa(t/3600) + ":" + twoDigits(t/60%60) + ":" + twoDigits(t%60))
	}
	return string(b)
}

func twoDigits(n int) string { return string([]byte{byte('0' + n/10), byte('0' + n%10)}) }

// decimal writes v divided by 10^digits without trailing zeros, so decimal(8250, 2) is "82.5".
func decimal(v, digits int) string {
	scale := 1
	for range digits {
		scale *= 10
	}
	s := strconv.Itoa(v / scale)
	frac := v % scale
	if frac == 0 {
		return s
	}
	f := []byte(strconv.Itoa(frac + scale))[1:]
	for f[len(f)-1] == '0' {
		f = f[:len(f)-1]
	}
	return s + "." + string(f)
}

// step is the smallest weight change in hundredths: a pair of the smallest common plates.
func step(unit string) int {
	if unit == "lb" {
		return 500
	}
	return 250
}

// bar is the weight of an empty barbell in hundredths.
func bar(unit string) int {
	if unit == "lb" {
		return 4500
	}
	return 2000
}

func roundTo(hundredths float64, step int) int { return int(hundredths/float64(step)+0.5) * step }
