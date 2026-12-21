<script lang="ts">
    import type { Editor } from './editor.svelte';
    import { formatToken, maxValue, type Kind, type Token } from './engine';
    import Icon from './Icon.svelte';

    let { editor }: { editor: Editor } = $props();

    const nouns: Record<string, string> = {
        kg: 'kilo',
        lb: 'pound',
        s: 'second',
        min: 'minute',
        h: 'hour',
        km: 'kilometer',
        m: 'meter',
    };

    // A clock time such as 10:48 steps by seconds, and a weight written without a unit by one.
    function noun(token: Token) {
        if (token.kind === 'reps') return 'rep';
        return nouns[token.unit] ?? (token.kind === 'duration' ? 'second' : 'unit');
    }

    function stepLabel(token: Token, more: boolean) {
        if (token.kind === 'effort') return `Effort one ${more ? 'more' : 'less'}`;
        return `One ${noun(token)} ${more ? 'more' : 'less'}`;
    }

    const labels: Record<Kind, string> = {
        sets: 'sets',
        reps: 'reps',
        weight: 'weight',
        duration: 'duration',
        distance: 'distance',
        effort: 'effort',
    };

    // Taps anywhere on the row keep the keyboard up and the caret in the note.
    const keepFocus = (event: MouseEvent) => event.preventDefault();
</script>

{#if editor.names.length || editor.numbers.length}
    <div
        class="row"
        role="toolbar"
        tabindex="-1"
        aria-label={editor.names.length ? 'Exercises' : 'Numbers in this line'}
        onmousedown={keepFocus}
    >
        {#each editor.names as name (name)}
            <button class="tile" onclick={() => editor.applyName(name)}>{name}</button>
        {/each}
        {#each editor.numbers as { token, kind, index } (index)}
            {#if editor.picked === index}
                <div class="step {kind}">
                    <!-- aria-disabled, as WebKit sends a disabled button no mousedown, so the tap would close the keyboard -->
                    <button
                        aria-label={stepLabel(token, false)}
                        aria-disabled={token.value <= 1}
                        onclick={() => editor.step(-1)}><Icon name="minus" size={20} /></button
                    >
                    <b aria-live="polite"><Icon name={kind} size={18} />{formatToken(token, token.value)}</b>
                    <button
                        aria-label={stepLabel(token, true)}
                        aria-disabled={token.value >= maxValue(token)}
                        onclick={() => editor.step(1)}><Icon name="plus" size={20} /></button
                    >
                </div>
            {:else}
                <button
                    class="tile {kind}"
                    aria-label="{formatToken(token, token.value)} {labels[kind]}"
                    onclick={() => editor.pick(index)}
                    ><Icon name={kind} size={18} />{formatToken(token, token.value)}</button
                >
            {/if}
        {/each}
    </div>
{/if}

<style>
    .row {
        flex: none;
        display: flex;
        align-items: center;
        gap: 6px;
        height: 56px;
        padding: 0 var(--margin);
        overflow-x: auto;
        scrollbar-width: none;
        font-size: var(--text-system);
        white-space: nowrap;
    }

    .row::-webkit-scrollbar {
        display: none;
    }

    .tile {
        flex: none;
        display: inline-flex;
        align-items: center;
        gap: 6px;
        height: 40px;
        padding: 0 12px;
        border-radius: 10px;
        background: var(--tile);
        color: var(--ink);
    }

    .tile:active {
        background: var(--tile-press);
    }

    .tile :global(.central) {
        color: var(--c);
    }

    /* Picked: it opens into minus, the number, plus */
    .step {
        flex: none;
        display: inline-flex;
        gap: 2px;
        height: 40px;
        color: var(--deep);
    }

    .step > * {
        display: flex;
        align-items: center;
        justify-content: center;
        gap: 6px;
        padding: 0 12px;
        border-radius: 3px;
        background: var(--tint);
        color: inherit;
    }

    .step button {
        width: 44px;
        padding: 0;
    }

    .step button:active {
        background: var(--press);
    }

    .step button[aria-disabled='true'] {
        cursor: default;
    }

    .step button[aria-disabled='true'] :global(.central) {
        opacity: 0.35;
    }

    .step > :first-child {
        border-radius: 10px 3px 3px 10px;
    }

    .step > :last-child {
        border-radius: 3px 10px 10px 3px;
    }

    /* Wide enough that plus stays under the thumb from 9 to 10 */
    .step b {
        min-width: 68px;
        font-weight: inherit;
    }
</style>
