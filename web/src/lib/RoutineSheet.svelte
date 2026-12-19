<script lang="ts">
    import { flushSync } from 'svelte';
    import { cubicOut } from 'svelte/easing';
    import { fade, fly } from 'svelte/transition';
    import { Editor } from './editor.svelte';
    import Icon from './Icon.svelte';
    import Note from './Note.svelte';
    import Row from './Row.svelte';
    import { data, save, type Line, type Routine } from './store.svelte';

    export type View = 'list' | 'new' | number;

    let {
        view = $bindable(),
        onadd,
    }: {
        view: View | undefined;
        onadd: (routine: Routine) => void;
    } = $props();

    let draft: { title: string; lines: Line[] } = $state({ title: '', lines: [{ text: '' }] });
    const editor = new Editor({ get: () => draft.lines, set: (lines) => (draft.lines = lines) }, { suggests: false });
    let title: HTMLInputElement | undefined = $state();
    let drag = $state(0);
    let dragFrom: number | undefined = $state();

    const routine = $derived(typeof view === 'number' ? data.routines[view] : undefined);

    function startNew() {
        draft = { title: '', lines: [{ text: '' }] };
        // Focus while the tap is still being handled, or iOS won't raise the keyboard.
        flushSync(() => (view = 'new'));
        title?.focus();
    }

    function saveNew() {
        const lines = draft.lines.map((line) => line.text.trim());
        while (lines.length && !lines.at(-1)) lines.pop();
        data.routines.push({ title: draft.title.trim(), lines });
        save();
        view = 'list';
    }

    function close() {
        view = undefined;
    }

    function dragMove(event: PointerEvent) {
        if (dragFrom !== undefined) drag = Math.max(0, event.clientY - dragFrom);
    }

    function dragEnd() {
        if (drag > 80) close();
        drag = 0;
        dragFrom = undefined;
    }
</script>

<svelte:window onkeydown={(event) => event.key === 'Escape' && close()} />

{#if view !== undefined}
    <button class="scrim" aria-label="Close routines" tabindex="-1" transition:fade={{ duration: 250 }} onclick={close}
    ></button>
    <div
        class={['sheet', { expanded: view !== 'list', dragging: dragFrom !== undefined }]}
        style:translate="0 {drag}px"
        role="dialog"
        aria-modal="true"
        aria-labelledby="sheet-title"
        transition:fly={{ y: 400, opacity: 1, duration: 350, easing: cubicOut }}
    >
        <div
            class="handle"
            role="presentation"
            onpointerdown={(event) => {
                dragFrom = event.clientY;
                event.currentTarget.setPointerCapture(event.pointerId);
            }}
            onpointermove={dragMove}
            onpointerup={dragEnd}
            onpointercancel={dragEnd}
        ></div>
        {#if view === 'list'}
            <h2 id="sheet-title" class="label">Add a routine</h2>
            <button class="new" aria-label="New routine" onclick={startNew}><Icon name="plus" size={22} /></button>
            <div class="scroll">
                {#each data.routines as routine, index (index)}
                    <button class="routine" onclick={() => (view = index)}>{routine.title}</button>
                {/each}
            </div>
        {:else}
            <div class="bar">
                <button aria-label="Back to routines" onclick={() => (view = 'list')}><Icon name="back" /></button>
                {#if view === 'new'}
                    <button class="save" aria-label="Save routine" disabled={!draft.title.trim()} onclick={saveNew}
                        ><Icon name="save" /></button
                    >
                {/if}
            </div>
            <div class="scroll">
                {#if view === 'new'}
                    <input
                        bind:this={title}
                        bind:value={draft.title}
                        id="sheet-title"
                        class="title"
                        placeholder="Routine name"
                        autocapitalize="words"
                        autocomplete="off"
                        autocorrect="off"
                        spellcheck="false"
                        enterkeyhint="next"
                        onkeydown={(event) => {
                            if (event.key !== 'Enter') return;
                            event.preventDefault();
                            editor.el?.focus();
                            editor.el?.setSelectionRange(0, 0);
                        }}
                    />
                {:else}
                    <h2 id="sheet-title" class="title">{routine?.title}</h2>
                {/if}
                <p class="how">
                    Exercises without numbers get a new suggestion<br />each time. Numbers you write always stay.
                </p>
                {#if view === 'new'}
                    <Note {editor} label="Exercises" />
                {:else}
                    {#each routine?.lines ?? [] as line, index (index)}
                        <p class="line">{line}</p>
                    {/each}
                {/if}
            </div>
            {#if view === 'new'}
                <Row {editor} />
            {:else if routine}
                <button class="add" onclick={() => onadd(routine)}>Add to today</button>
            {/if}
        {/if}
    </div>
{/if}

<style>
    .scrim {
        position: absolute;
        inset: 0;
        background: var(--scrim);
    }

    .sheet {
        position: absolute;
        inset: auto 0 0;
        display: flex;
        flex-direction: column;
        height: calc(246px + var(--safe-bottom));
        padding: 0 var(--margin) var(--safe-bottom);
        border-radius: 34px 34px 0 0;
        background: var(--bg);
        transition:
            height 0.4s cubic-bezier(0.32, 0.72, 0, 1),
            translate 0.3s cubic-bezier(0.32, 0.72, 0, 1);
    }

    .sheet.expanded {
        height: calc(100% - var(--safe-top) - 8px);
    }

    .sheet.dragging {
        transition: none;
    }

    /* The grabber, with room around it to drag the sheet down by */
    .handle {
        flex: none;
        height: 20px;
        margin: 0 calc(-1 * var(--margin));
        touch-action: none;
    }

    .handle::before {
        content: '';
        display: block;
        width: 36px;
        height: 5px;
        margin: 6px auto 0;
        border-radius: 3px;
        background: var(--grabber);
    }

    .label {
        flex: none;
        margin: 6px 0 8px;
        font: inherit;
        font-size: var(--text-quiet);
        line-height: 20px;
        letter-spacing: -0.02em;
        color: var(--quiet);
    }

    .new {
        position: absolute;
        top: 15px;
        right: var(--margin);
        display: grid;
        place-items: center end;
        width: 44px;
        height: 44px;
        margin-right: -2px;
    }

    .scroll {
        flex: 1;
        min-height: 0;
        margin: 0 calc(-1 * var(--margin));
        padding: 0 var(--margin);
        overflow-y: auto;
        overscroll-behavior: contain;
        scrollbar-width: none;
    }

    .routine {
        display: block;
        width: 100%;
        height: var(--line);
        line-height: var(--line);
        text-align: left;
        white-space: nowrap;
    }

    .bar {
        flex: none;
        display: flex;
        justify-content: space-between;
        align-items: center;
        height: var(--line);
    }

    .bar button {
        display: grid;
        place-items: center start;
        min-width: 44px;
        height: 44px;
        margin-left: -8px;
    }

    .bar .save {
        place-items: center end;
        margin: 0 -3px 0 0;
    }

    .bar .save:disabled {
        color: var(--muted);
        cursor: default;
    }

    .title {
        display: block;
        width: 100%;
        height: var(--line);
        padding: 0;
        border: 0;
        outline: none;
        background: none;
        font: inherit;
        line-height: var(--line);
        caret-color: var(--reps);
    }

    .title::placeholder {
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

    .line {
        height: var(--line);
        line-height: var(--line);
        white-space: nowrap;
    }

    .sheet > :global(.row) {
        margin: 0 calc(-1 * var(--margin));
    }

    .add {
        flex: none;
        height: 50px;
        margin-bottom: 12px;
        border-radius: 14px;
        background: var(--ink);
        color: var(--bg);
        font-size: var(--text-system);
    }
</style>
