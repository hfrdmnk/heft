// Stand-in for the engine's WebAssembly parser, which will replace this function. Spans are UTF-16 offsets.

export type Kind = 'sets' | 'reps' | 'weight' | 'duration' | 'distance' | 'effort';

export type Token = {
    kind: Kind;
    value: number;
    unit: string;
    start: number;
    end: number;
};

export type ParsedLine = {
    name: string;
    nameEnd: number;
    tokens: Token[];
};

const weightUnits = ['kg', 'lb', 'lbs'];
const durationUnits = ['s', 'sec', 'min', 'h'];
const distanceUnits = ['km', 'm', 'mi'];

function readNumber(text: string, at: number): number {
    let end = at;
    while (end < text.length && /[\d.]/.test(text[end])) end++;
    return end;
}

function kindOfUnit(unit: string): Kind | undefined {
    if (unit === '') return 'reps';
    if (weightUnits.includes(unit)) return 'weight';
    if (durationUnits.includes(unit)) return 'duration';
    if (distanceUnits.includes(unit)) return 'distance';
}

// Reads one whitespace-separated word, such as "8x60kg", "3x10", "45s", "10:48" or "@8", into tokens.
function readWord(text: string, start: number, end: number): Token[] | undefined {
    const word = text.slice(start, end);

    const effort = /^@(\d+(?:\.\d+)?)$/.exec(word);
    if (effort) return [{ kind: 'effort', value: Number(effort[1]), unit: '@', start, end }];

    const clock = /^(\d+):([0-5]\d)$/.exec(word);
    if (clock) return [{ kind: 'duration', value: Number(clock[1]) * 60 + Number(clock[2]), unit: ':', start, end }];

    const parts: { value: number; unit: string; start: number; end: number }[] = [];
    let at = start;
    while (at < end) {
        const numberEnd = readNumber(text, at);
        if (numberEnd === at) return;
        let unitEnd = numberEnd;
        while (
            unitEnd < end &&
            /[a-z]/i.test(text[unitEnd]) &&
            !(text[unitEnd] === 'x' && /\d/.test(text[unitEnd + 1] ?? ''))
        )
            unitEnd++;
        const value = Number(text.slice(at, numberEnd));
        if (Number.isNaN(value)) return;
        parts.push({ value, unit: text.slice(numberEnd, unitEnd), start: at, end: unitEnd });
        if (unitEnd === end) break;
        if (text[unitEnd] !== 'x') return;
        at = unitEnd + 1;
    }

    const units = parts.map((part) => kindOfUnit(part.unit.toLowerCase()));
    if (!units.every((kind) => kind !== undefined)) return;
    const read = (...order: Kind[]) => parts.map((part, index) => ({ ...part, kind: order[index] }));
    if (parts.length === 1) return read(units[0]);
    // 3x10 is 3 sets of 10 reps, 8x60kg is 8 reps at 60 kg, and 3x8x60kg is both.
    const kinds = units.join(' ');
    if (kinds === 'reps reps') return read('sets', 'reps');
    if (kinds === 'reps weight') return read('reps', 'weight');
    if (kinds === 'reps reps weight') return read('sets', 'reps', 'weight');
}

// Reads a reps list such as "8,8,7" as the engine does: a sets token over the whole list, then each set's reps.
function readList(text: string, start: number, word: string): Token[] | undefined {
    if (!word.includes(',')) return readWord(text, start, start + word.length);
    if (!/^\d+(,\d+)+$/.test(word)) return;
    const reps = [...word.matchAll(/\d+/g)].map((n): Token => ({
        kind: 'reps',
        value: Number(n[0]),
        unit: '',
        start: start + n.index,
        end: start + n.index + n[0].length,
    }));
    return [{ kind: 'sets', value: reps.length, unit: '', start, end: start + word.length }, ...reps];
}

export function parseLine(text: string): ParsedLine {
    const tokens: Token[] = [];
    let nameEnd = text.length;
    const words = text.matchAll(/\S+/g);
    for (const word of words) {
        const read = /^[\d@]/.test(word[0]) ? readList(text, word.index, word[0]) : undefined;
        if (!read) {
            if (tokens.length) break;
            continue;
        }
        if (!tokens.length) nameEnd = word.index;
        tokens.push(...read);
    }
    if (!tokens.length) nameEnd = text.length;
    return { name: text.slice(0, nameEnd).trim(), nameEnd, tokens };
}

export function formatToken(token: Token, value: number): string {
    if (token.unit === '@') return `@${value}`;
    if (token.unit === ':') return `${Math.floor(value / 60)}:${String(value % 60).padStart(2, '0')}`;
    return `${value}${token.unit}`;
}
