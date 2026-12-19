package engine

// Kind says what a token's number measures.
type Kind uint8

const (
	Reps Kind = iota + 1
	Weight
	Duration
	Distance
	Effort
	Sets
)

func (k Kind) String() string {
	switch k {
	case Reps:
		return "reps"
	case Weight:
		return "weight"
	case Duration:
		return "duration"
	case Distance:
		return "distance"
	case Effort:
		return "effort"
	case Sets:
		return "sets"
	}
	return ""
}

// Span is the byte range [Start, End) of a line.
type Span struct{ Start, End int }

// Token is one quantity written on a line.
type Token struct {
	Kind Kind
	// Span covers the token as written, unit or keyword included, such as "60kg", "@8" or "rpe 7.5".
	Span Span
	// Number covers only the number the editor adjusts, such as "60", "8" or "10:48". It is empty for the
	// sets token of a reps list such as 8,8,7, whose count is not written.
	Number Span
	// Unit is one of kg, lb, s, min, h, m, km, rpe and rir, or empty for reps, sets, clock times and
	// weights written without a unit.
	Unit string
}

// Set holds the values of one set. A value the line does not give is zero.
type Set struct {
	// Sets is how many sets the line stands for: N for multi-set notation such as 3x10 or 8,8,7, 1 for
	// any other line with a value, and 0 for a line without one.
	Sets int
	Reps int
	// Weight is the number exactly as written, such as "82.5".
	Weight string
	// Unit is kg or lb, or empty when the weight has none, as in 3x8x60.
	Unit    string
	Seconds int
	Metres  int
	// Effort is the number exactly as written, on the scale in EffortScale: rpe or rir.
	Effort      string
	EffortScale string
}

// Line is a parsed workout line. Name is the text before the numbers, or after them when nothing comes
// before; Note is any text after the numbers when the name comes first.
type Line struct {
	Name     string
	NameSpan Span
	Note     string
	NoteSpan Span
	Tokens   []Token
	Set      Set
}

type field uint8

const (
	hasSets field = 1 << iota
	hasReps
	hasWeight
	hasSeconds
	hasMetres
	hasEffort
)

type parser struct {
	s      string
	has    field
	set    Set
	tokens []Token
}

// ParseLine reads one workout line, such as "Bench press 8x60kg @8".
func ParseLine(text string) Line {
	p := parser{s: text}
	start, end := -1, 0
	for i := 0; i < len(text) && start < 0; i++ {
		if i == 0 || isSpace(text[i-1]) {
			if e, ok := p.item(i); ok {
				start, end = i, e
			}
		}
	}
	for start >= 0 {
		e, ok := p.item(skipSeps(text, end))
		if !ok {
			break
		}
		end = e
	}
	if p.has != 0 && p.has&hasSets == 0 {
		p.set.Sets = 1
	}

	l := Line{Tokens: p.tokens, Set: p.set}
	if start < 0 {
		l.NameSpan = trim(text, 0, len(text))
	} else {
		l.NameSpan, l.NoteSpan = trim(text, 0, start), trim(text, end, len(text))
		if l.NameSpan.Start == l.NameSpan.End {
			l.NameSpan, l.NoteSpan = l.NoteSpan, Span{}
		}
	}
	l.Name = text[l.NameSpan.Start:l.NameSpan.End]
	l.Note = text[l.NoteSpan.Start:l.NoteSpan.End]
	return l
}

// item parses one quantity starting at i, such as "3x8x60kg" or "rpe 7.5", and returns where it ends. It
// changes nothing when no quantity starts at i or when the quantity repeats a value the line already has.
func (p *parser) item(i int) (int, bool) {
	saved := *p
	if end, ok := p.effort(i); ok && p.boundary(end) {
		return end, true
	}
	*p = saved
	ops, n := p.operands(i)
	for ; n > 0; n-- {
		if end := ops[n-1].span.End; p.assign(ops[:n]) && p.boundary(end) {
			return end, true
		}
		*p = saved
	}
	return 0, false
}

func (p *parser) boundary(i int) bool {
	return i == len(p.s) || isSep(p.s[i]) || p.s[i] == '@'
}

func (p *parser) effort(i int) (int, bool) {
	s := p.s
	if i >= len(s) {
		return 0, false
	}
	scale := "rpe"
	var j, end int
	if s[i] == '@' {
		// "@ 100 kg" means at 100 kg; only a number without a unit is effort.
		op, ok := p.operand(skipSpace(s, i+1))
		switch {
		case !ok || op.list != nil:
			return 0, false
		case op.kind == Weight:
			return op.span.End, p.weight(op)
		case op.kind != 0:
			return 0, false
		}
		j, end = op.number.Start, op.number.End
	} else {
		w := word(s, i)
		switch lower(s[i:w]) {
		case "rpe":
		case "rir":
			scale = "rir"
		default:
			return 0, false
		}
		j = skipSpace(s, w)
		end = number(s, j)
		if end == j {
			return 0, false
		}
	}
	if p.has&hasEffort != 0 {
		return 0, false
	}
	p.has |= hasEffort
	p.set.Effort, p.set.EffortScale = s[j:end], scale
	p.tokens = append(p.tokens, Token{Kind: Effort, Span: Span{i, end}, Number: Span{j, end}, Unit: scale})
	return end, true
}

// operand is one number of a set expression such as 3x8x60kg, with its unit.
type operand struct {
	span, number Span
	// kind is Weight, Duration or Distance, or 0 for a number without a unit.
	kind  Kind
	unit  string
	value int
	// list holds the numbers of a reps list such as 8,8,7.
	list []Span
}

func (p *parser) operands(i int) ([3]operand, int) {
	var ops [3]operand
	n := 0
	for n < len(ops) {
		op, ok := p.operand(i)
		if !ok {
			break
		}
		ops[n] = op
		n++
		if i, ok = p.multiplier(op.span.End); !ok {
			break
		}
	}
	return ops, n
}

func (p *parser) operand(i int) (operand, bool) {
	s := p.s
	if secs, end, ok := clock(s, i); ok {
		return operand{span: Span{i, end}, number: Span{i, end}, kind: Duration, value: secs}, true
	}
	end := number(s, i)
	if end == i {
		return operand{}, false
	}
	// A reps list takes no unit, so a single comma followed by a unit is a decimal point, as in 82,5kg or
	// 82,5 kg; otherwise 8,5 is a reps list.
	if end < len(s) && s[end] == ',' && digits(s, i) == end {
		if e := digits(s, end+1); e > end+1 {
			u := skipSpace(s, e)
			if kind, _, _ := unit(s[u:word(s, u)]); kind != 0 {
				end = e
			}
		}
	}
	op := operand{span: Span{i, end}, number: Span{i, end}}
	if end+1 < len(s) && s[end] == ',' && isDigit(s[end+1]) {
		op.list = []Span{op.number}
		for end+1 < len(s) && s[end] == ',' && isDigit(s[end+1]) {
			e := number(s, end+1)
			op.list = append(op.list, Span{end + 1, e})
			end = e
		}
		op.span.End = end
		return op, true
	}
	j := skipSpace(s, end)
	w := word(s, j)
	kind, name, scale := unit(s[j:w])
	if kind == 0 {
		return op, true
	}
	op.kind, op.unit, op.span.End = kind, name, w
	if scale != 0 {
		v, ok := whole(s[i:end], scale)
		if !ok {
			return operand{}, false
		}
		op.value = v
	}
	return op, true
}

// unit returns the kind and normalized name of a unit word, with the scale that converts it to seconds or
// metres; weights have no scale.
func unit(w string) (Kind, string, int64) {
	switch lower(w) {
	case "kg", "kgs":
		return Weight, "kg", 0
	case "lb", "lbs":
		return Weight, "lb", 0
	case "s", "sec", "secs":
		return Duration, "s", 1
	case "min", "mins":
		return Duration, "min", 60
	case "h", "hr", "hrs":
		return Duration, "h", 3600
	case "m":
		return Distance, "m", 1
	case "k", "km":
		return Distance, "km", 1000
	}
	return 0, "", 0
}

// multiplier reads the x, × or * between two operands, spaces allowed around it, and returns where the
// next operand starts.
func (p *parser) multiplier(i int) (int, bool) {
	s := p.s
	j := skipSpace(s, i)
	switch {
	case j < len(s) && s[j] == '*':
		j++
	case j < len(s) && (s[j] == 'x' || s[j] == 'X') && word(s, j) == j+1:
		j++
	case len(s)-j >= len("×") && s[j:j+len("×")] == "×":
		j += len("×")
	default:
		return 0, false
	}
	return skipSpace(s, j), true
}

// assign reads a set expression by the shape of its operands: b is a number without a unit, l a reps list,
// w a weight, and v a duration or distance.
func (p *parser) assign(ops []operand) bool {
	var shape [3]byte
	for i, op := range ops {
		switch {
		case op.list != nil:
			shape[i] = 'l'
		case op.kind == 0:
			shape[i] = 'b'
		case op.kind == Weight:
			shape[i] = 'w'
		default:
			shape[i] = 'v'
		}
	}
	switch string(shape[:len(ops)]) {
	case "b":
		return p.reps(ops[0].number)
	case "l":
		return p.list(ops[0])
	case "w":
		return p.weight(ops[0])
	case "v":
		return p.measure(ops[0])
	case "bw":
		return p.reps(ops[0].number) && p.weight(ops[1])
	case "lw":
		return p.list(ops[0]) && p.weight(ops[1])
	case "wb":
		return p.weight(ops[0]) && p.reps(ops[1].number)
	case "bb":
		return p.sets(ops[0]) && p.reps(ops[1].number)
	case "bv":
		return p.sets(ops[0]) && p.measure(ops[1])
	case "bbw", "bbb":
		return p.sets(ops[0]) && p.reps(ops[1].number) && p.weight(ops[2])
	}
	return false
}

func (p *parser) reps(n Span) bool {
	v, ok := whole(p.s[n.Start:n.End], 1)
	if !ok || p.has&hasReps != 0 {
		return false
	}
	p.has |= hasReps
	p.set.Reps = v
	p.tokens = append(p.tokens, Token{Kind: Reps, Span: n, Number: n})
	return true
}

func (p *parser) sets(op operand) bool {
	v, ok := whole(p.s[op.number.Start:op.number.End], 1)
	if !ok || v == 0 || p.has&hasSets != 0 {
		return false
	}
	p.has |= hasSets
	p.set.Sets = v
	p.tokens = append(p.tokens, Token{Kind: Sets, Span: op.span, Number: op.number})
	return true
}

func (p *parser) list(op operand) bool {
	if p.has&hasSets != 0 {
		return false
	}
	p.has |= hasSets
	p.set.Sets = len(op.list)
	p.tokens = append(p.tokens, Token{Kind: Sets, Span: op.span, Number: Span{op.span.Start, op.span.Start}})
	if !p.reps(op.list[0]) {
		return false
	}
	for _, n := range op.list[1:] {
		if _, ok := whole(p.s[n.Start:n.End], 1); !ok {
			return false
		}
		p.tokens = append(p.tokens, Token{Kind: Reps, Span: n, Number: n})
	}
	return true
}

func (p *parser) weight(op operand) bool {
	if p.has&hasWeight != 0 {
		return false
	}
	p.has |= hasWeight
	w := p.s[op.number.Start:op.number.End]
	for i := 0; i < len(w); i++ {
		if w[i] == ',' {
			w = w[:i] + "." + w[i+1:]
		}
	}
	p.set.Weight, p.set.Unit = w, op.unit
	p.tokens = append(p.tokens, Token{Kind: Weight, Span: op.span, Number: op.number, Unit: op.unit})
	return true
}

func (p *parser) measure(op operand) bool {
	if op.kind == Duration {
		if p.has&hasSeconds != 0 {
			return false
		}
		p.has |= hasSeconds
		p.set.Seconds = op.value
	} else {
		if p.has&hasMetres != 0 {
			return false
		}
		p.has |= hasMetres
		p.set.Metres = op.value
	}
	p.tokens = append(p.tokens, Token{Kind: op.kind, Span: op.span, Number: op.number, Unit: op.unit})
	return true
}

// clock reads a time written as m:ss or h:mm:ss and returns it in seconds.
func clock(s string, i int) (int, int, bool) {
	end := digits(s, i)
	if end == i {
		return 0, 0, false
	}
	first, ok := whole(s[i:end], 1)
	total, parts := int64(first), 0
	for ok && parts < 2 && end+3 <= len(s) && s[end] == ':' && digits(s, end+1) == end+3 {
		part := int64(s[end+1]-'0')*10 + int64(s[end+2]-'0')
		if part >= 60 {
			return 0, 0, false
		}
		total = total*60 + part
		end += 3
		parts++
	}
	if !ok || parts == 0 || total > maxValue {
		return 0, 0, false
	}
	return int(total), end, true
}

const maxValue = 1<<31 - 1

// whole converts a decimal number to a whole multiple of 1/scale, so whole("2.5", 1000) is 2500 metres. It
// fails when the result has a fraction or does not fit in 31 bits.
func whole(num string, scale int64) (int, bool) {
	var v, div int64 = 0, 1
	fraction := false
	for i := 0; i < len(num); i++ {
		if num[i] == '.' || num[i] == ',' {
			fraction = true
			continue
		}
		if i >= 15 {
			return 0, false
		}
		v = v*10 + int64(num[i]-'0')
		if fraction {
			div *= 10
		}
	}
	v *= scale
	if v%div != 0 || v/div > maxValue {
		return 0, false
	}
	return int(v / div), true
}

// number reads digits with an optional decimal part, such as 82.5, and returns where they end.
func number(s string, i int) int {
	end := digits(s, i)
	if end > i && end+1 < len(s) && s[end] == '.' && isDigit(s[end+1]) {
		end = digits(s, end+1)
	}
	return end
}

func digits(s string, i int) int {
	for i < len(s) && isDigit(s[i]) {
		i++
	}
	return i
}

// word returns where the letters starting at i end. Bytes of multi-byte characters count as letters, so a
// unit glued to a non-ASCII word is no unit.
func word(s string, i int) int {
	for i < len(s) && (s[i]|0x20 >= 'a' && s[i]|0x20 <= 'z' || s[i] >= 0x80) {
		i++
	}
	return i
}

// lower returns ASCII letters in lower case; it only serves short unit and keyword words.
func lower(w string) string {
	var b [4]byte
	if len(w) > len(b) {
		return ""
	}
	for i := 0; i < len(w); i++ {
		b[i] = w[i] | 0x20
	}
	return string(b[:len(w)])
}

func skipSpace(s string, i int) int {
	for i < len(s) && isSpace(s[i]) {
		i++
	}
	return i
}

func isSpace(b byte) bool { return b == ' ' || b == '\t' }

func skipSeps(s string, i int) int {
	for i < len(s) && isSep(s[i]) {
		i++
	}
	return i
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

// isSep reports whether b separates quantities from each other and from words.
func isSep(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n' || b == ',' || b == ';'
}

func trim(s string, start, end int) Span {
	for start < end && (isSep(s[start]) || s[start] == ':' || s[start] == '-') {
		start++
	}
	for end > start && (isSep(s[end-1]) || s[end-1] == ':' || s[end-1] == '-') {
		end--
	}
	return Span{start, end}
}
