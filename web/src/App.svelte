<script lang="ts">
    import { onMount, tick } from 'svelte';
    import { Editor } from './lib/editor.svelte';
    import { parseLine } from './lib/engine';
    import { suggestLine } from './lib/exercises';
    import Icon from './lib/Icon.svelte';
    import Note from './lib/Note.svelte';
    import RoutineSheet, { type View } from './lib/RoutineSheet.svelte';
    import Row from './lib/Row.svelte';
    import Settings from './lib/Settings.svelte';
    import { save } from './lib/records';
    import { data, today, type Routine } from './lib/store.svelte';

    if (data.days[today]?.at(-1)?.text !== '') data.days[today] = [...(data.days[today] ?? []), { text: '' }];

    const editor = new Editor(
        {
            get: () => data.days[today],
            set: (lines) => {
                data.days[today] = lines;
                save();
            },
        },
        { suggests: true },
    );

    const date = new Date().toLocaleDateString('en-GB', { weekday: 'short', day: 'numeric', month: 'short' });

    let viewport: { top: number; height: number } | undefined = $state();
    let sheet: View | undefined = $state();
    /** Timer and Stats aren't designed yet, so their tabs open nothing. */
    let tab: 'today' | 'settings' = $state('today');
    let scroller: HTMLElement;

    // iOS shrinks innerHeight with the keyboard too; the root's client height stays the layout viewport's.
    const keyboard = $derived(viewport !== undefined && viewport.height < document.documentElement.clientHeight - 120);

    // The app follows the visual viewport, so the row above the keyboard sits right on it and the note ends above both.
    // A note scrolled to its end stays there when that size changes, as it does while the app launches.
    onMount(() => {
        scroller.scrollTop = scroller.scrollHeight;
        const visual = window.visualViewport;
        if (!visual) return;
        const follow = async (top: number, height: number) => {
            const atEnd = scroller.scrollTop + scroller.clientHeight >= scroller.scrollHeight - 1;
            viewport = { top, height };
            await tick();
            if (atEnd) scroller.scrollTop = scroller.scrollHeight;
        };
        const update = () => follow(visual.offsetTop, visual.height);
        // Safari resizes the visual viewport only once the keyboard has slid away, about 440ms later, and its address
        // bar would cover the note meanwhile. So the app takes the full height as soon as nothing that types has focus.
        const keyboardClosing = (event: FocusEvent) => {
            if (event.relatedTarget instanceof HTMLInputElement || event.relatedTarget instanceof HTMLTextAreaElement)
                return;
            follow(0, document.documentElement.clientHeight);
        };
        update();
        visual.addEventListener('resize', update);
        visual.addEventListener('scroll', update);
        window.addEventListener('focusout', keyboardClosing);
        return () => {
            visual.removeEventListener('resize', update);
            visual.removeEventListener('scroll', update);
            window.removeEventListener('focusout', keyboardClosing);
        };
    });

    async function toEnd() {
        await tick();
        scroller.scrollTo({ top: scroller.scrollHeight, behavior: 'smooth' });
    }

    /** The note opens at its end, where you write, as it does on launch. */
    async function openTab(name: string) {
        if (name !== 'today' && name !== 'settings') return;
        tab = name;
        await tick();
        if (name === 'today') scroller.scrollTop = scroller.scrollHeight;
    }

    function openRoutines() {
        sheet = 'list';
        toEnd();
    }

    function addRoutine(routine: Routine) {
        const lines = data.days[today].slice(0, -1);
        for (const text of routine.lines) {
            const { name, tokens } = parseLine(text);
            if (!text.trim()) lines.push({ text: '' });
            else if (tokens.length) lines.push({ text, planned: true });
            else lines.push(suggestLine(name, lines));
        }
        data.days[today] = [...lines, { text: '' }];
        save();
        sheet = undefined;
        toEnd();
    }

    const tabs = [
        { name: 'today', label: 'Today' },
        { name: 'timer', label: 'Timer' },
        { name: 'stats', label: 'Stats' },
        { name: 'settings', label: 'Settings' },
    ] as const;
</script>

<div
    id="app"
    class={{ keyboard }}
    style:top={viewport ? `${viewport.top}px` : undefined}
    style:height={viewport ? `${viewport.height}px` : undefined}
>
    <header>
        {#if tab === 'today'}
            <h1>Today</h1>
            <time datetime={today}>{date}</time>
        {:else}
            <h1>Settings</h1>
        {/if}
    </header>
    <main bind:this={scroller} class={{ 'making-room': sheet === 'list' }} hidden={tab !== 'today'}>
        <Note {editor} label="Today's exercises" decorate onroutines={openRoutines} />
    </main>
    {#if tab === 'settings'}
        <Settings />
    {/if}
    {#if editor.focused}
        <Row {editor} />
    {:else}
        <nav>
            {#each tabs as { name, label } (name)}
                <button
                    aria-label={label}
                    aria-current={name === tab ? 'page' : undefined}
                    onclick={() => openTab(name)}
                >
                    <Icon {name} size={25} />
                </button>
            {/each}
        </nav>
    {/if}
    <RoutineSheet bind:view={sheet} onadd={addRoutine} />
</div>

<style>
    #app {
        position: fixed;
        top: 0;
        left: 0;
        right: 0;
        height: 100%;
        display: flex;
        flex-direction: column;
        overflow: hidden;
        /* iOS colors the status bar's band from what covers the top edge, and keeps the scrim's grey after it closes unless the app has a color of its own */
        background: var(--bg);
    }

    /* The keyboard covers the home indicator */
    #app.keyboard {
        --safe-bottom: 0px;
    }

    header {
        flex: none;
        display: flex;
        justify-content: space-between;
        padding: calc(var(--safe-top) + 12px) var(--margin) 12px;
        font-size: var(--text-quiet);
        line-height: 20px;
        letter-spacing: -0.02em;
        color: var(--quiet);
    }

    h1 {
        font: inherit;
    }

    /* The note scrolls under the header and fades out there */
    main {
        flex: 1;
        min-height: 0;
        display: flex;
        flex-direction: column;
        padding: 0 var(--margin) 8px;
        overflow-y: auto;
        overscroll-behavior: contain;
        scrollbar-width: none;
        mask-image: linear-gradient(transparent, #000 28px);
    }

    main[hidden] {
        display: none;
    }

    main > :global(.note) {
        flex: 1 0 auto;
    }

    /* The collapsed routine sheet covers the tab bar and more, so the writing line stays above it */
    main.making-room {
        padding-bottom: 207px;
    }

    nav {
        flex: none;
        display: grid;
        grid-template-columns: repeat(4, 1fr);
        height: calc(49px + var(--safe-bottom));
        padding: 2px 8px 0;
    }

    nav button {
        display: grid;
        place-items: center;
        height: 48px;
        color: var(--quiet);
    }

    nav button[aria-current] {
        color: var(--ink);
    }
</style>
