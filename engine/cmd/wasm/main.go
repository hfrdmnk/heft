// Command wasm exports engine.ParseLine for TinyGo's wasm-unknown target; engine/build-wasm.sh builds it.
//
// JavaScript calls _initialize once after instantiating the module. It passes a line by calling alloc with
// its UTF-8 length, writing the bytes at the returned address and calling parse_line with the length.
// parse_line returns the address and length of a JSON result packed into one i64. Spans in the result are
// UTF-8 byte offsets.
package main

import (
	"strconv"
	"unsafe"

	"heft/engine"
)

func main() {}

var input, output []byte

// alloc returns the address of a buffer of size bytes for the next line.
//
//go:wasmexport alloc
func alloc(size uint32) uint32 {
	if uint32(cap(input)) < size {
		input = make([]byte, size)
	}
	input = input[:size]
	return uint32(uintptr(unsafe.Pointer(unsafe.SliceData(input))))
}

// parseLine parses the size bytes written to alloc's buffer and returns address<<32 | length of the JSON
// result, which stays valid until the next call. Any call can grow memory, which detaches the ArrayBuffer
// JavaScript holds, so JavaScript must read memory.buffer again after every call, alloc included.
//
//go:wasmexport parse_line
func parseLine(size uint32) uint64 {
	line := engine.ParseLine(unsafe.String(unsafe.SliceData(input), size))
	output = appendLine(output[:0], line)
	return uint64(uintptr(unsafe.Pointer(unsafe.SliceData(output))))<<32 | uint64(len(output))
}

func appendLine(b []byte, l engine.Line) []byte {
	b = append(b, `{"name":`...)
	b = appendString(b, l.Name)
	b = append(b, `,"nameSpan":`...)
	b = appendSpan(b, l.NameSpan)
	b = append(b, `,"note":`...)
	b = appendString(b, l.Note)
	b = append(b, `,"noteSpan":`...)
	b = appendSpan(b, l.NoteSpan)
	b = append(b, `,"tokens":[`...)
	for i, t := range l.Tokens {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, `{"kind":"`...)
		b = append(b, t.Kind.String()...)
		b = append(b, `","span":`...)
		b = appendSpan(b, t.Span)
		b = append(b, `,"number":`...)
		b = appendSpan(b, t.Number)
		b = append(b, `,"unit":`...)
		b = appendString(b, t.Unit)
		b = append(b, '}')
	}
	s := l.Set
	b = append(b, `],"set":{"sets":`...)
	b = strconv.AppendInt(b, int64(s.Sets), 10)
	b = append(b, `,"reps":`...)
	b = strconv.AppendInt(b, int64(s.Reps), 10)
	b = append(b, `,"weight":`...)
	b = appendString(b, s.Weight)
	b = append(b, `,"unit":`...)
	b = appendString(b, s.Unit)
	b = append(b, `,"seconds":`...)
	b = strconv.AppendInt(b, int64(s.Seconds), 10)
	b = append(b, `,"metres":`...)
	b = strconv.AppendInt(b, int64(s.Metres), 10)
	b = append(b, `,"effort":`...)
	b = appendString(b, s.Effort)
	b = append(b, `,"effortScale":`...)
	b = appendString(b, s.EffortScale)
	return append(b, "}}"...)
}

func appendSpan(b []byte, s engine.Span) []byte {
	b = append(b, '[')
	b = strconv.AppendInt(b, int64(s.Start), 10)
	b = append(b, ',')
	b = strconv.AppendInt(b, int64(s.End), 10)
	return append(b, ']')
}

// appendString writes s as a JSON string. strconv.Quote does not fit: its \x and \U escapes are not JSON.
func appendString(b []byte, s string) []byte {
	const hex = "0123456789abcdef"
	b = append(b, '"')
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"' || c == '\\':
			b = append(b, '\\', c)
		case c < 0x20:
			b = append(b, `\u00`...)
			b = append(b, hex[c>>4], hex[c&0xf])
		default:
			b = append(b, c)
		}
	}
	return append(b, '"')
}
