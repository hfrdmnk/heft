import { adopt, claim, merge, onSaved, pending } from './records';

// Syncs the log with the user's PDS through the server once they're logged in. Logged out, it stays on this device.

type User = { did: string; handle: string };

/** The logged-in user, null when logged out, or undefined until the server has said. */
export const account: { user: User | null | undefined } = $state({ user: undefined });

let running = false;
let again: 'push' | 'pull' | undefined;
let retry: ReturnType<typeof setTimeout> | undefined;
let soon: ReturnType<typeof setTimeout> | undefined;

function api(method: string, path: string, body?: unknown) {
    const token = document.cookie.match(/(?:^|; )XSRF-TOKEN=([^;]*)/)?.[1];
    return fetch(path, {
        method,
        headers: {
            Accept: 'application/json',
            ...(body === undefined ? {} : { 'Content-Type': 'application/json' }),
            ...(token ? { 'X-XSRF-TOKEN': decodeURIComponent(token) } : {}),
        },
        body: body === undefined ? undefined : JSON.stringify(body),
    });
}

function later(seconds: number, pull: boolean) {
    clearTimeout(retry);
    retry = setTimeout(() => sync(pull), seconds * 1000);
}

/** Whether to go on. A 429 waits as long as the server asks, and other failures try again in a few minutes. */
function usable(response: Response, pull: boolean): boolean {
    if (response.ok) return true;
    if (response.status === 401) account.user = null;
    else if (response.status === 429) later(Number(response.headers.get('Retry-After')) || 60, pull);
    else later(300, pull);
    return false;
}

/** Pushes what changed here, then with pull takes in what changed elsewhere. */
async function sync(pull: boolean) {
    if (!account.user) return;
    if (running) {
        again = pull || again === 'pull' ? 'pull' : 'push';
        return;
    }
    running = true;
    try {
        for (let changes = pending(); changes; changes = pending()) {
            const response = await api('PATCH', '/api/log', changes);
            if (!usable(response, pull)) return;
            await adopt(changes, await response.json());
        }
        if (pull) {
            const response = await api('GET', '/api/log');
            if (!usable(response, pull)) return;
            await merge(await response.json());
        }
    } catch {
        later(60, pull);
    } finally {
        running = false;
        if (again) {
            const next = again === 'pull';
            again = undefined;
            sync(next);
        }
    }
}

/** Asks the server who's logged in, and syncs when someone is. */
async function connect() {
    try {
        const response = await api('GET', '/api/user');
        if (response.status === 401) account.user = null;
        if (!response.ok) return;
        const user: User = await response.json();
        await claim(user.did);
        account.user = user;
        sync(true);
    } catch {
        // Offline: the log stays here until the app is opened again.
    }
}

export function startSync() {
    onSaved(() => {
        clearTimeout(soon);
        soon = setTimeout(() => sync(false), 2000);
    });
    document.addEventListener('visibilitychange', () => {
        if (document.visibilityState !== 'visible') return;
        if (account.user === undefined) connect();
        else sync(true);
    });
    connect();
}

export async function logOut() {
    const response = await api('DELETE', '/api/session');
    if (response.ok) account.user = null;
}
