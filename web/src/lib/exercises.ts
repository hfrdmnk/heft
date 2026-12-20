import { parseLine, suggest, suggestNames, type Kind } from './engine';
import { history, type Line, type Mark } from './store.svelte';

const same = (a: string, b: string) => a.trim().toLowerCase() === b.trim().toLowerCase();

/** Names done before that start with the query or have a word that does, then the catalogue's. */
export function matchingNames(query: string, recent: string[]): string[] {
    const q = query.trim().toLowerCase();
    if (!q) return [];
    const names = new Map<string, string>();
    for (const name of recent) {
        const lower = name.toLowerCase();
        if (name && !names.has(lower) && (lower.startsWith(q) || lower.includes(` ${q}`))) names.set(lower, name);
    }
    for (const name of suggestNames(q, 10)) if (!names.has(name.toLowerCase())) names.set(name.toLowerCase(), name);
    return [...names.values()];
}

const page = (lines: Line[]) => lines.map((line) => line.text).join('\n');

/**
 * The planned line the engine suggests for an exercise, after the lines of today that come before it. Past days give
 * only what was done.
 */
export function suggestLine(name: string, before: Line[]): Line {
    const past = history().map((day) => page(day.filter((line) => !line.planned)));
    const { text, icon } = suggest(name, page(before), past);
    if (!text) return { text: name };
    const mark: Mark | undefined = icon === 'arrow' ? 'up' : icon === 'wand' ? 'first' : undefined;
    return { text: `${name} ${text}`, planned: true, mark };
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

export type Noticed = 'pr' | Mark;

/** What the app noticed on each of today's lines. */
export function marks(lines: Line[], history: Line[][]): (Noticed | undefined)[] {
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
    return lines.map((line, index) => (trophies.has(index) ? 'pr' : line.planned ? line.mark : undefined));
}
