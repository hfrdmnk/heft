<script lang="ts">
    import { tick } from 'svelte';
    import type { Editor } from './editor.svelte';
    import { parseLine } from './engine';
    import { marks, type Noticed } from './exercises';
    import Icon from './Icon.svelte';
    import { history, type Line } from './store.svelte';

    let {
        editor,
        label,
        decorate = false,
        onroutines,
    }: {
        editor: Editor;
        label: string;
        /** Today's note shows planned numbers, play buttons and what the app noticed; a routine shows only what was written. */
        decorate?: boolean;
        onroutines?: () => void;
    } = $props();

    const markLabels: Record<Noticed, string> = {
        pr: 'New PR',
        up: 'More than last time suggested',
        first: 'Suggested for your first time',
    };

    const noticed = $derived(
        decorate
            ? marks(editor.lines, history()).map((mark, index) =>
                  mark === 'pr' && index === editor.typed ? undefined : mark,
              )
            : [],
    );

    function pieces(line: Line, index: number) {
        const { nameEnd, tokens } = parseLine(line.text);
        const here = index === editor.current.index;
        const picked = here && editor.picked !== undefined ? tokens[editor.picked] : undefined;
        const caret = here && editor.focused && editor.collapsed ? editor.caret - editor.current.start : undefined;
        const end = line.text.length;
        const cuts = [...new Set([0, nameEnd, picked?.start ?? 0, picked?.end ?? 0, end])].sort((a, b) => a - b);
        const parts = cuts.length > 1 ? cuts.slice(0, -1).map((start, i) => [start, cuts[i + 1]]) : [[0, 0]];
        return parts.map(([start, stop], i) => ({
            text: line.text.slice(start, stop),
            caret:
                caret !== undefined && caret >= start && (caret < stop || (caret === stop && i === parts.length - 1))
                    ? caret - start
                    : undefined,
            planned: decorate && line.planned && start >= nameEnd,
            kind: picked && start === picked.start ? picked.kind : undefined,
        }));
    }

    function scrollerOf(lines: HTMLElement) {
        let box = lines.parentElement;
        while (box && getComputedStyle(box).overflowY !== 'auto') box = box.parentElement;
        return box;
    }

    function reveal(lines: HTMLElement) {
        const line = editor.focused ? lines.querySelector('.caret')?.closest('.line') : undefined;
        const scroller = scrollerOf(lines);
        if (!line || !scroller) return;
        const { top, bottom } = line.getBoundingClientRect();
        const view = scroller.getBoundingClientRect();
        const fade = 28;
        if (bottom > view.bottom) scroller.scrollTop += bottom - view.bottom;
        else if (top < view.top + fade) scroller.scrollTop -= view.top + fade - top;
    }

    /** When the keyboard, the row or a new line changes the space, the caret's line moves back into view. */
    function keepCaretInView(lines: HTMLElement) {
        const scroller = scrollerOf(lines);
        if (!scroller) return;
        const observer = new ResizeObserver(() => reveal(lines));
        observer.observe(scroller);
        observer.observe(lines);
        return () => observer.disconnect();
    }

    /** Return and the row move the caret without typing, so the note follows it there too. */
    async function followCaret(lines: HTMLElement, caret: number) {
        await tick();
        if (caret === editor.caret) reveal(lines);
    }

    function timer(line: Line) {
        if (!decorate) return;
        const token = parseLine(line.text).tokens.find((token) => token.kind === 'duration' && token.unit);
        if (!token) return;
        const unit = { s: 'second', min: 'minute', h: 'hour' }[token.unit];
        return `Start ${token.value} ${unit} timer`;
    }
</script>

<svelte:document onselectionchange={() => editor.selectionChange()} />

<!-- iOS draws a textarea's caret as tall as its 44px lines, so the note draws its own, keyed to restart the blink when it moves -->
{#snippet caret()}{#key editor.caret}<i class="caret"></i>{/key}{/snippet}

<div class="note">
    <!-- A tap that focuses the note moves the caret without a selectionchange on iOS, so the click reports it -->
    <textarea
        bind:this={editor.el}
        class={editor.picked === undefined ? undefined : editor.current.parsed.tokens[editor.picked]?.kind}
        value={editor.text}
        aria-label={label}
        autocapitalize="sentences"
        autocomplete="off"
        autocorrect="off"
        spellcheck="false"
        oninput={(event) => editor.input(event)}
        onkeydown={(event) => editor.keydown(event)}
        onfocus={() => editor.focus()}
        onclick={() => editor.selectionChange()}
        onblur={() => editor.blur()}></textarea>
    <div class="lines" {@attach keepCaretInView} {@attach (lines) => void followCaret(lines, editor.caret)}>
        {#each editor.lines as line, index (index)}
            <div class={['line', { planned: decorate && line.planned }]}>
                {#if index === editor.lines.length - 1 && !line.text}
                    <span class="text muted"
                        >{#if index === editor.current.index && editor.focused}{@render caret()}{/if}Write an exercise…</span
                    >
                    {#if onroutines}
                        <button class="side" aria-label="Insert a routine" aria-haspopup="dialog" onclick={onroutines}>
                            <Icon name="routine" size={22} />
                        </button>
                    {/if}
                {:else}
                    <span class="text"
                        >{#each pieces(line, index) as piece, i (i)}<span
                                class={[piece.kind, { muted: piece.planned, at: piece.kind }]}
                                >{#if piece.caret === undefined}{piece.text}{:else}{piece.text.slice(
                                        0,
                                        piece.caret,
                                    )}{@render caret()}{piece.text.slice(piece.caret)}{/if}</span
                            >{/each}{#if timer(line)}<span class="play"
                                ><button aria-label={timer(line)}><Icon name="play" size={16} /></button></span
                            >{/if}</span
                    >
                    {#if noticed[index]}
                        <span class="side {noticed[index]}"
                            ><Icon name={noticed[index]} size={22} label={markLabels[noticed[index]]} /></span
                        >
                    {/if}
                {/if}
            </div>
        {/each}
    </div>
</div>

<style>
    .note {
        position: relative;
    }

    textarea,
    .line {
        white-space: pre-wrap;
        overflow-wrap: break-word;
        line-height: var(--line);
        padding: 0 32px 0 0;
    }

    /* The textarea does the typing, selecting and undoing; the lines over it show what was typed */
    textarea {
        position: absolute;
        inset: 0;
        width: 100%;
        height: 100%;
        border: 0;
        border-radius: 0;
        background: none;
        resize: none;
        overflow: hidden;
        outline: none;
        color: transparent;
        -webkit-text-fill-color: transparent;
        caret-color: transparent;
    }

    .lines {
        position: relative;
        pointer-events: none;
    }

    /* A flex row, so the whitespace between its parts never becomes text the textarea doesn't have */
    .line {
        position: relative;
        display: flex;
        min-height: var(--line);
    }

    .text {
        flex: 1;
        min-width: 0;
    }

    .muted {
        color: var(--muted);
    }

    /* The number being adjusted. Underlined, since the lines must keep the textarea's glyph positions, so a tint could
    only grow over its neighbors */
    .at {
        color: var(--deep);
        text-decoration: underline 2px var(--c);
        text-decoration-skip-ink: none;
        text-underline-offset: 6px;
    }

    .caret {
        position: relative;
        display: inline-block;
        width: 0;
        height: 24px;
        vertical-align: -5px;
    }

    .caret::after {
        content: '';
        position: absolute;
        inset: 0 auto 0 -1px;
        width: 2px;
        border-radius: 1px;
        background: var(--deep, var(--reps));
        animation: blink 1s steps(1) 0.5s infinite;
    }

    @keyframes blink {
        50% {
            opacity: 0;
        }
    }

    .side {
        position: absolute;
        top: 0;
        right: -2px;
        display: grid;
        place-items: center end;
        height: var(--line);
    }

    button.side {
        width: var(--line);
        color: var(--muted);
        pointer-events: auto;
    }

    .pr {
        color: var(--pr);
    }

    .up {
        color: var(--up);
    }

    .first {
        color: var(--first);
    }

    .play {
        position: relative;
    }

    .play button {
        position: absolute;
        top: 50%;
        left: 0;
        display: grid;
        place-items: center start;
        width: 36px;
        height: var(--line);
        padding-left: 7px;
        transform: translateY(-50%);
        color: var(--muted);
        pointer-events: auto;
    }

    .planned .play button {
        color: var(--duration);
    }
</style>
