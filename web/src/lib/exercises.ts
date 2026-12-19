import { parseLine, type Kind, type Token } from './parse';
import type { Line } from './store.svelte';

// A stand-in catalogue until one is chosen: each name with what to suggest the first time.
const catalogue: Record<string, string> = {
    'Bench press': '8x40kg',
    'Barbell row': '8x40kg',
    'Biceps curl': '10x10kg',
    'Couch stretch': '2min',
    'Dead hang': '30s',
    'Dead lift': '5x80kg',
    'Face pull': '12x15kg',
    'Lat pulldown': '10x40kg',
    'Lateral raise': '12x6kg',
    'Leg curl': '12x30kg',
    'Leg extension': '12x30kg',
    'Leg press': '10x60kg',
    Plank: '30s',
    'Pull ups': '5',
    'Push ups': '10',
    Run: '2km',
    'Shoulder press': '8x30kg',
    Squat: '5x60kg',
};

const same = (a: string, b: string) => a.trim().toLowerCase() === b.trim().toLowerCase();

/** Names that start with the query, then names with a word that does. Recently done ones come first. */
export function matchingNames(query: string, recent: string[]): string[] {
    const q = query.trim().toLowerCase();
    if (!q) return [];
    const names = new Map<string, string>();
    for (const name of [...recent, ...Object.keys(catalogue).sort()]) {
        if (name && !names.has(name.toLowerCase())) names.set(name.toLowerCase(), name);
    }
    const all = [...names.values()];
    const starts = all.filter((name) => name.toLowerCase().startsWith(q));
    return [...starts, ...all.filter((name) => !starts.includes(name) && name.toLowerCase().includes(` ${q}`))];
}

export function formatToken(token: Token, value: number): string {
    if (token.unit === '@') return `@${value}`;
    if (token.unit === ':') return `${Math.floor(value / 60)}:${String(value % 60).padStart(2, '0')}`;
    return `${value}${token.unit}`;
}

export function withValue(text: string, token: Token, value: number): string {
    return text.slice(0, token.start) + formatToken(token, value) + text.slice(token.end);
}

const order: Kind[] = ['weight', 'reps', 'distance', 'duration'];

/** How much a line did, compared kind by kind, heaviest first. */
function score(text: string): number[] {
    const { tokens } = parseLine(text);
    return order.map((kind) => tokens.find((token) => token.kind === kind)?.value ?? 0);
}

function beats(a: number[], b: number[]): boolean {
    const index = a.findIndex((value, i) => value !== b[i]);
    return index >= 0 && a[index] > b[index];
}

function best(texts: string[]): number[] | undefined {
    return texts
        .map(score)
        .reduce<number[] | undefined>((top, next) => (!top || beats(next, top) ? next : top), undefined);
}

function done(lines: Line[], name: string): string[] {
    return lines
        .filter((line) => !line.planned && same(parseLine(line.text).name, name) && parseLine(line.text).tokens.length)
        .map((line) => line.text);
}

/** The numbers to suggest for an exercise. A placeholder until the progression rules are decided. */
export function suggest(name: string, history: Line[][]): string | undefined {
    const lastDay = history.find((lines) => done(lines, name).length);
    if (!lastDay) return Object.entries(catalogue).find(([known]) => same(known, name))?.[1];

    const top = done(lastDay, name).reduce((a, b) => (beats(score(b), score(a)) ? b : a));
    const tokens = parseLine(top).tokens.filter((token) => token.kind !== 'effort' && token.kind !== 'sets');
    const from = tokens[0].start;
    const numbers = top.slice(from, tokens[tokens.length - 1].end);
    const step = tokens.find((token) => token.kind === 'weight') ?? tokens.find((token) => token.kind === 'reps');
    if (!step) return numbers;
    const value = step.kind === 'weight' ? step.value + 2.5 : step.value + 1;
    return withValue(numbers, { ...step, start: step.start - from, end: step.end - from }, value);
}

export type Mark = 'pr' | 'up' | 'first';

/** What the app noticed on each of today's lines. */
export function marks(lines: Line[], history: Line[][]): (Mark | undefined)[] {
    const past = (name: string) => best(history.flatMap((day) => done(day, name)));
    const trophies = new Set<number>();
    for (const name of new Set(lines.map((line) => parseLine(line.text).name.toLowerCase()))) {
        const record = past(name);
        const today = best(done(lines, name));
        if (!record || !today || !beats(today, record)) continue;
        trophies.add(
            lines.findIndex(
                (line) => !line.planned && same(parseLine(line.text).name, name) && !beats(today, score(line.text)),
            ),
        );
    }
    return lines.map((line, index) => {
        if (trophies.has(index)) return 'pr';
        if (!line.planned || !line.suggested || !parseLine(line.text).tokens.length) return;
        const record = past(parseLine(line.text).name);
        if (!record) return 'first';
        return beats(score(line.text), record) ? 'up' : undefined;
    });
}
