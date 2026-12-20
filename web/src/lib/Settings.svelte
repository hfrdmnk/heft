<script lang="ts">
    import { account, logOut } from './sync.svelte';

    let handle = $state('');
    let error = $state('');
    let busy = $state(false);

    async function logIn(event: SubmitEvent) {
        event.preventDefault();
        if (!handle.trim() || busy) return;
        const url = `/oauth/login?handle=${encodeURIComponent(handle.trim())}`;
        busy = true;
        error = '';
        try {
            // Only a request that expects JSON gets the server's 422 for an unknown handle; a page load would be sent
            // back without it. Any other answer is the way to the user's server, so the page follows it.
            const response = await fetch(url, { headers: { Accept: 'application/json' }, redirect: 'manual' });
            if (response.status === 422) error = (await response.json()).errors.handle[0];
            else if (response.status >= 400) error = 'Logging in didn’t work. Try again in a moment.';
            else location.assign(url);
        } catch {
            error = 'Heft can’t be reached. Check your connection.';
        } finally {
            busy = false;
        }
    }
</script>

<section class="settings">
    {#if account.user}
        <p class="label">Logged in as</p>
        <p class="line">{account.user.handle}</p>
        <p class="how">Your log syncs to your own server. Logging out keeps it on this device too.</p>
        <button class="quiet" onclick={logOut}>Log out</button>
    {:else if account.user === null}
        <form onsubmit={logIn}>
            <label class="label" for="handle">Your handle</label>
            <!-- A textarea, so a long handle wraps instead of being cut off at the margin -->
            <textarea
                id="handle"
                class="line"
                bind:value={handle}
                placeholder="you.bsky.social"
                autocapitalize="none"
                autocomplete="username"
                autocorrect="off"
                spellcheck="false"
                enterkeyhint="go"
                onkeydown={(event) => {
                    if (event.key !== 'Enter') return;
                    event.preventDefault();
                    event.currentTarget.form?.requestSubmit();
                }}></textarea>
            <p class={['how', { error }]} aria-live="polite">
                {error || 'Log in to keep your log in sync across devices. Until then it stays on this device.'}
            </p>
            <button disabled={!handle.trim() || busy}>Log in</button>
        </form>
    {/if}
</section>

<style>
    .settings {
        flex: 1;
        min-height: 0;
        padding: 0 var(--margin);
        overflow-y: auto;
    }

    form {
        display: contents;
    }

    .label {
        display: block;
        font-size: var(--text-quiet);
        line-height: 20px;
        letter-spacing: -0.02em;
        color: var(--quiet);
    }

    /* Lines of 24px padded to 44px, since iOS draws a textarea's caret as tall as its lines */
    .line {
        display: block;
        width: 100%;
        min-height: var(--line);
        padding: 10px 0;
        border: 0;
        border-radius: 0;
        outline: none;
        background: none;
        font: inherit;
        line-height: 24px;
        overflow-wrap: anywhere;
        resize: none;
        field-sizing: content;
        caret-color: var(--reps);
    }

    .line::placeholder {
        color: var(--muted);
        opacity: 1;
    }

    .how {
        margin-bottom: 24px;
        font-size: var(--text-quiet);
        line-height: 20px;
        letter-spacing: -0.02em;
        color: var(--quiet);
    }

    .how.error {
        color: var(--ink);
    }

    button {
        display: block;
        width: 100%;
        height: 50px;
        border-radius: 14px;
        background: var(--ink);
        color: var(--bg);
        font-size: var(--text-system);
    }

    button:disabled {
        background: var(--tile);
        color: var(--muted);
        cursor: default;
    }

    button.quiet {
        background: var(--tile);
        color: var(--ink);
    }

    button.quiet:active {
        background: var(--tile-press);
    }
</style>
