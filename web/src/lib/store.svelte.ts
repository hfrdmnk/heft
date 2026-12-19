import { today } from './day';
import { sample } from './sample';

export { today };

// Keeps the notes in the browser until the server stores them.

export type Line = { text: string; planned?: boolean; suggested?: boolean };
export type Routine = { title: string; lines: string[] };
export type Data = { days: Record<string, Line[]>; routines: Routine[] };

const key = 'heft';

function load(): Data {
    const saved = localStorage.getItem(key);
    if (saved) return JSON.parse(saved);
    return import.meta.env.DEV ? sample() : { days: {}, routines: [] };
}

export const data: Data = $state(load());

export function save() {
    localStorage.setItem(key, JSON.stringify(data));
}

/** Past days, most recent first. */
export function history(): Line[][] {
    return Object.keys(data.days)
        .filter((day) => day < today)
        .sort()
        .reverse()
        .map((day) => data.days[day]);
}
