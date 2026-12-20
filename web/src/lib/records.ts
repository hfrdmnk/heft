import { sample } from './sample';
import { data, type Data, type Line, type Mark } from './store.svelte';

// Keeps the notes in IndexedDB. Each line and routine is a record with a key that survives edits and moves, and
// a record edited since the server last had it is dirty until a push confirms it.

/** A line as the server holds it, plus what only this device needs. */
export type LineRecord = {
    key: string;
    date: string;
    position: number;
    text: string;
    status: 'planned' | 'done';
    updatedAt: string;
    mark?: Mark;
    dirty?: true;
};
export type RoutineRecord = { key: string; title: string; lines: string[]; updatedAt: string; dirty?: true };
export type Deleted = { lines: string[]; routines: string[] };

const lineRecords = new Map<string, LineRecord>();
const routineRecords = new Map<string, RoutineRecord>();
const deleted = { lines: new Set<string>(), routines: new Set<string>() };
let db: IDBDatabase;

function request<T>(req: IDBRequest<T>): Promise<T> {
    return new Promise((resolve, reject) => {
        req.onsuccess = () => resolve(req.result);
        req.onerror = () => reject(req.error);
    });
}

function open(): Promise<IDBDatabase> {
    const req = indexedDB.open('heft', 1);
    req.onupgradeneeded = () => {
        req.result.createObjectStore('lines', { keyPath: 'key' });
        req.result.createObjectStore('routines', { keyPath: 'key' });
        req.result.createObjectStore('meta');
    };
    return request(req);
}

let lastTid = 0n;

/** A record key: microseconds since 1970 and a random clock id, in sortable base32, as atproto's TIDs are. */
export function tid(): string {
    const micros = BigInt(Date.now()) * 1000n;
    lastTid = micros > lastTid ? micros : lastTid + 1n;
    let value = (lastTid << 10n) | BigInt(Math.floor(Math.random() * 1024));
    let key = '';
    for (let i = 0; i < 13; i++) {
        key = '234567abcdefghijklmnopqrstuvwxyz'[Number(value & 31n)] + key;
        value >>= 5n;
    }
    return key;
}

function rebuildDays(dates: Iterable<string>) {
    for (const date of dates) {
        const lines: Line[] = [...lineRecords.values()]
            .filter((record) => record.date === date)
            .sort((a, b) => a.position - b.position || a.key.localeCompare(b.key))
            .map(({ key, text, status, mark }) => ({ key, text, planned: status === 'planned' || undefined, mark }));
        // The writing line ends each day without being a record of its own.
        if (lines.at(-1)?.text !== '' || !lines.length) lines.push({ text: '' });
        data.days[date] = lines;
    }
}

function rebuildRoutines() {
    data.routines = [...routineRecords.values()]
        .sort((a, b) => a.key.localeCompare(b.key))
        .map(({ key, title, lines }) => ({ key, title, lines }));
}

/** Last version's notes, from before IndexedDB. */
function fromLocalStorage(): Data | undefined {
    const saved = localStorage.getItem('heft');
    return saved ? JSON.parse(saved) : undefined;
}

export async function loadStore() {
    db = await open();
    const tx = db.transaction(['lines', 'routines', 'meta']);
    const [lines, routines, gone] = await Promise.all([
        request<LineRecord[]>(tx.objectStore('lines').getAll()),
        request<RoutineRecord[]>(tx.objectStore('routines').getAll()),
        request<Deleted | undefined>(tx.objectStore('meta').get('deleted')),
    ]);
    for (const record of lines) lineRecords.set(record.key, record);
    for (const record of routines) routineRecords.set(record.key, record);
    for (const key of gone?.lines ?? []) deleted.lines.add(key);
    for (const key of gone?.routines ?? []) deleted.routines.add(key);

    if (!lines.length && !routines.length) {
        const old = fromLocalStorage() ?? (import.meta.env.DEV ? sample() : undefined);
        if (old) {
            data.days = old.days;
            data.routines = old.routines;
            await persist();
            localStorage.removeItem('heft');
            return;
        }
    }
    rebuildDays(new Set(lines.map((record) => record.date)));
    rebuildRoutines();
}

let timer: ReturnType<typeof setTimeout> | undefined;
const listeners = new Set<() => void>();

/** Called after each change that was saved; sync pushes from here. */
export function onSaved(listener: () => void) {
    listeners.add(listener);
}

export function save() {
    clearTimeout(timer);
    timer = setTimeout(persist, 300);
}

/**
 * Saves edits still waiting for save's timer, so what the server sent can't replace them. Like persist, it changes
 * the records before it returns, so the caller's changes that follow come after it.
 */
function flush() {
    if (timer === undefined) return;
    clearTimeout(timer);
    persist();
}

/** Finds what changed since the last save, gives it a fresh updatedAt and writes it. */
function persist(): Promise<void> {
    timer = undefined;
    const now = new Date().toISOString();
    const tx = db.transaction(['lines', 'routines', 'meta'], 'readwrite');
    const lines = tx.objectStore('lines');
    const routines = tx.objectStore('routines');
    const seen = new Set<string>();

    for (const [date, day] of Object.entries(data.days)) {
        day.forEach((line, position) => {
            if (position === day.length - 1 && !line.text) return;
            line.key ??= tid();
            seen.add(line.key);
            const status = line.planned ? 'planned' : 'done';
            const old = lineRecords.get(line.key);
            const edited =
                !old ||
                old.text !== line.text ||
                old.status !== status ||
                old.position !== position ||
                old.date !== date;
            if (!edited && old.mark === line.mark) return;
            const record: LineRecord = edited
                ? {
                      key: line.key,
                      date,
                      position,
                      text: line.text,
                      status,
                      updatedAt: now,
                      mark: line.mark,
                      dirty: true,
                  }
                : { ...old, mark: line.mark };
            lineRecords.set(line.key, record);
            deleted.lines.delete(line.key);
            lines.put(record);
        });
    }
    for (const key of lineRecords.keys()) {
        if (seen.has(key)) continue;
        lineRecords.delete(key);
        deleted.lines.add(key);
        lines.delete(key);
    }

    seen.clear();
    for (const routine of data.routines) {
        routine.key ??= tid();
        seen.add(routine.key);
        const old = routineRecords.get(routine.key);
        if (old && old.title === routine.title && old.lines.join('\n') === routine.lines.join('\n')) continue;
        const record: RoutineRecord = {
            key: routine.key,
            title: routine.title,
            lines: [...routine.lines],
            updatedAt: now,
            dirty: true,
        };
        routineRecords.set(routine.key, record);
        deleted.routines.delete(routine.key);
        routines.put(record);
    }
    for (const key of routineRecords.keys()) {
        if (seen.has(key)) continue;
        routineRecords.delete(key);
        deleted.routines.add(key);
        routines.delete(key);
    }

    writeDeleted(tx);
    return done(tx).then(() => {
        for (const listener of listeners) listener();
    });
}

function writeDeleted(tx: IDBTransaction) {
    tx.objectStore('meta').put({ lines: [...deleted.lines], routines: [...deleted.routines] }, 'deleted');
}

function done(tx: IDBTransaction): Promise<void> {
    return new Promise((resolve, reject) => {
        tx.oncomplete = () => resolve();
        tx.onerror = () => reject(tx.error);
    });
}

// What sync needs

export type SyncedLine = Omit<LineRecord, 'mark' | 'dirty'>;
export type SyncedRoutine = Omit<RoutineRecord, 'dirty'>;
export type Changes = { lines: SyncedLine[]; routines: SyncedRoutine[]; deleted: Deleted };
export type Log = { lines: SyncedLine[]; routines: SyncedRoutine[] };

const synced = ({ key, date, position, text, status, updatedAt }: LineRecord): SyncedLine => ({
    key,
    date,
    position,
    text,
    status,
    updatedAt,
});
const syncedRoutine = ({ key, title, lines, updatedAt }: RoutineRecord): SyncedRoutine => ({
    key,
    title,
    lines,
    updatedAt,
});

/** The next push, within the server's limits, or undefined when nothing waits. */
export function pending(): Changes | undefined {
    const lines = [...lineRecords.values()].filter((record) => record.dirty).slice(0, 200);
    const routines = [...routineRecords.values()].filter((record) => record.dirty).slice(0, 50);
    const gone = { lines: [...deleted.lines].slice(0, 200), routines: [...deleted.routines].slice(0, 50) };
    if (!lines.length && !routines.length && !gone.lines.length && !gone.routines.length) return;
    return { lines: lines.map(synced), routines: routines.map(syncedRoutine), deleted: gone };
}

/**
 * Notes which account the log syncs with. When it's another one than last time, as on a first login, everything is
 * dirty again so the next pushes upload the whole log.
 */
export async function claim(did: string) {
    if ((await request(db.transaction('meta').objectStore('meta').get('did'))) === did) return;
    const tx = db.transaction(['lines', 'routines', 'meta'], 'readwrite');
    for (const record of lineRecords.values()) tx.objectStore('lines').put(Object.assign(record, { dirty: true }));
    for (const record of routineRecords.values())
        tx.objectStore('routines').put(Object.assign(record, { dirty: true }));
    tx.objectStore('meta').put(did, 'did');
    await done(tx);
}

/**
 * Takes in what the server answered: records it kept from a newer edit elsewhere, and keys deleted there. Records
 * sent and unchanged since are clean now.
 */
export async function adopt(sent: Changes, kept: Changes) {
    flush();
    const tx = db.transaction(['lines', 'routines', 'meta'], 'readwrite');
    const days = new Set<string>();
    let routinesChanged = false;
    for (const line of sent.lines) {
        const record = lineRecords.get(line.key);
        if (record?.dirty && record.updatedAt === line.updatedAt) {
            delete record.dirty;
            tx.objectStore('lines').put(record);
        }
    }
    for (const routine of sent.routines) {
        const record = routineRecords.get(routine.key);
        if (record?.dirty && record.updatedAt === routine.updatedAt) {
            delete record.dirty;
            tx.objectStore('routines').put(record);
        }
    }
    for (const key of sent.deleted.lines) deleted.lines.delete(key);
    for (const key of sent.deleted.routines) deleted.routines.delete(key);

    for (const line of kept.lines) {
        const old = lineRecords.get(line.key);
        if (old) days.add(old.date);
        days.add(line.date);
        putLine(tx, line, old);
    }
    for (const routine of kept.routines) {
        routinesChanged = true;
        putRoutine(tx, routine);
    }
    for (const key of kept.deleted.lines) {
        const old = lineRecords.get(key);
        if (!old) continue;
        days.add(old.date);
        lineRecords.delete(key);
        tx.objectStore('lines').delete(key);
    }
    for (const key of kept.deleted.routines) {
        routinesChanged = routineRecords.delete(key) || routinesChanged;
        tx.objectStore('routines').delete(key);
    }
    writeDeleted(tx);
    rebuildDays(days);
    if (routinesChanged) rebuildRoutines();
    await done(tx);
}

function putLine(tx: IDBTransaction, line: SyncedLine, old: LineRecord | undefined) {
    const record: LineRecord = { ...line, mark: old?.text === line.text ? old.mark : undefined };
    lineRecords.set(line.key, record);
    tx.objectStore('lines').put(record);
}

function putRoutine(tx: IDBTransaction, routine: SyncedRoutine) {
    const record = { ...routine };
    routineRecords.set(routine.key, record);
    tx.objectStore('routines').put(record);
}

/**
 * Takes in the whole log from the server. Records edited here since the last push stay as they are, and records the
 * server lacks were deleted elsewhere, unless they were never pushed.
 */
export async function merge(log: Log) {
    flush();
    const tx = db.transaction(['lines', 'routines'], 'readwrite');
    const days = new Set<string>();
    let routinesChanged = false;
    const remoteLines = new Set<string>();
    for (const line of log.lines) {
        remoteLines.add(line.key);
        const old = lineRecords.get(line.key);
        if (old?.dirty || (old && same(old, line))) continue;
        if (old) days.add(old.date);
        days.add(line.date);
        putLine(tx, line, old);
    }
    for (const [key, record] of lineRecords) {
        if (remoteLines.has(key) || record.dirty) continue;
        days.add(record.date);
        lineRecords.delete(key);
        tx.objectStore('lines').delete(key);
    }
    const remoteRoutines = new Set<string>();
    for (const routine of log.routines) {
        remoteRoutines.add(routine.key);
        const old = routineRecords.get(routine.key);
        if (old?.dirty || old?.updatedAt === routine.updatedAt) continue;
        routinesChanged = true;
        putRoutine(tx, routine);
    }
    for (const [key, record] of routineRecords) {
        if (remoteRoutines.has(key) || record.dirty) continue;
        routinesChanged = true;
        routineRecords.delete(key);
        tx.objectStore('routines').delete(key);
    }
    rebuildDays(days);
    if (routinesChanged) rebuildRoutines();
    await done(tx);
}

function same(a: SyncedLine, b: SyncedLine) {
    return a.updatedAt === b.updatedAt && a.text === b.text && a.position === b.position && a.status === b.status;
}
