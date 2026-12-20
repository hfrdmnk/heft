import { today } from './day';

export { today };

// The notes as the app shows them. records.ts keeps them in IndexedDB.

export type Mark = 'up' | 'first';
export type Line = { key?: string; text: string; planned?: boolean; mark?: Mark };
export type Routine = { key?: string; title: string; lines: string[] };
export type Data = { days: Record<string, Line[]>; routines: Routine[] };

export const data: Data = $state({ days: {}, routines: [] });

/** Past days, most recent first. */
export function history(): Line[][] {
    return Object.keys(data.days)
        .filter((day) => day < today)
        .sort()
        .reverse()
        .map((day) => data.days[day]);
}
