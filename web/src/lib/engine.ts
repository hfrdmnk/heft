import wasmUrl from '../../../engine/dist/engine.wasm?url';

// The engine's WebAssembly: engine/cmd/wasm/main.go describes the protocol. Spans here are UTF-16 offsets.

export type Kind = 'sets' | 'reps' | 'weight' | 'duration' | 'distance' | 'effort';

export type Token = {
    kind: Kind;
    /** The number as a value; a clock time such as 10:48 in seconds. */
    value: number;
    /** kg, lb, s, min, h, m or km, or empty for reps, sets, effort, clock times and weights without a unit. */
    unit: string;
    /** The token as written, such as "60kg" or "@8". */
    text: string;
    start: number;
    end: number;
    /** Only the number the editor adjusts, such as "60" in "60kg". Empty for the sets of a list such as 8,8,7. */
    number: { start: number; end: number };
};

export type ParsedLine = {
    name: string;
    /** Where the numbers start, or the end of the line when it has none. */
    nameEnd: number;
    tokens: Token[];
};

export type Suggestion = { text: string; icon: '' | 'arrow' | 'wand' };

type Span = [number, number];

let exports: WebAssembly.Exports;
const encoder = new TextEncoder();
const decoder = new TextDecoder();

export async function loadEngine() {
    ({ exports } = (await WebAssembly.instantiateStreaming(fetch(wasmUrl))).instance);
    call('_initialize');
}

function call(name: string, ...args: number[]) {
    const fn = exports[name];
    if (typeof fn !== 'function') throw new Error(`The engine has no ${name}`);
    return fn(...args);
}

// Any call can grow memory and detach the buffer it had, so each read takes it anew.
function memory(): ArrayBuffer {
    const { memory } = exports;
    if (!(memory instanceof WebAssembly.Memory)) throw new Error('The engine has no memory');
    return memory.buffer;
}

/** Writes text where the next call reads it. */
function write(text: string): Uint8Array {
    const bytes = encoder.encode(text);
    const at = call('alloc', bytes.length);
    new Uint8Array(memory(), at, bytes.length).set(bytes);
    return bytes;
}

function read<T>(packed: bigint): T {
    const at = Number(packed >> 32n);
    const length = Number(packed & 0xffffffffn);
    return JSON.parse(decoder.decode(new Uint8Array(memory(), at, length)));
}

/** UTF-16 offset of each UTF-8 byte offset of text. */
function utf16Offsets(text: string, bytes: Uint8Array): Uint32Array {
    const offsets = new Uint32Array(bytes.length + 1);
    let byte = 0;
    for (let i = 0; i < text.length; i++) {
        const code = text.codePointAt(i)!;
        const size = code < 0x80 ? 1 : code < 0x800 ? 2 : code < 0x10000 ? 3 : 4;
        for (let b = 0; b < size; b++) offsets[byte + b] = i;
        byte += size;
        if (code > 0xffff) i++;
    }
    offsets[byte] = text.length;
    return offsets;
}

function numberValue(number: string): number {
    return number.includes(':')
        ? number.split(':').reduce((total, part) => total * 60 + Number(part), 0)
        : Number(number);
}

// Every line in view is parsed on each keystroke, and the same lines repeat across days.
const parsed = new Map<string, ParsedLine>();

export function parseLine(text: string): ParsedLine {
    const cached = parsed.get(text);
    if (cached) return cached;
    const bytes = write(text);
    const line = read<{ nameSpan: Span; tokens: { kind: Kind; span: Span; number: Span; unit: string }[] }>(
        call('parse_line', bytes.length),
    );
    const at = utf16Offsets(text, bytes);
    const tokens = line.tokens.map(({ kind, span, number, unit }): Token => {
        const [start, end] = [at[span[0]], at[span[1]]];
        const numberSpan = { start: at[number[0]], end: at[number[1]] };
        return {
            kind,
            unit,
            start,
            end,
            text: text.slice(start, end),
            number: numberSpan,
            value: numberValue(text.slice(numberSpan.start, numberSpan.end)),
        };
    });
    const result = {
        name: text.slice(at[line.nameSpan[0]], at[line.nameSpan[1]]),
        nameEnd: tokens[0]?.start ?? text.length,
        tokens,
    };
    parsed.set(text, result);
    return result;
}

/** The next set of an exercise, from today's page so far and earlier pages, newest first. */
export function suggest(name: string, today: string, past: string[]): Suggestion {
    const bytes = write([name, today, ...past].join('\0'));
    const { text, icon } = read<Suggestion>(call('suggest', bytes.length));
    return { text, icon };
}

export function suggestNames(prefix: string, limit: number): string[] {
    const bytes = write(prefix);
    return read<string[]>(call('suggest_names', bytes.length, limit));
}

function formatNumber(token: Token, value: number): string {
    if (!token.text.includes(':')) return String(value);
    const parts = [Math.floor(value / 3600), Math.floor(value / 60) % 60, value % 60];
    const written = token.text.split(':').length;
    const shown = written === 3 ? parts : [Math.floor(value / 60), value % 60];
    return shown.map((part, i) => (i ? String(part).padStart(2, '0') : String(part))).join(':');
}

/** The token as written, with value in place of its number. */
export function formatToken(token: Token, value: number): string {
    const from = token.number.start - token.start;
    return token.text.slice(0, from) + formatNumber(token, value) + token.text.slice(token.number.end - token.start);
}

/** The highest value the token takes: effort is RPE, which tops out at 10. */
export function maxValue(token: Token): number {
    return token.kind === 'effort' ? 10 : Infinity;
}

export function withValue(text: string, token: Token, value: number): string {
    return text.slice(0, token.number.start) + formatNumber(token, value) + text.slice(token.number.end);
}
