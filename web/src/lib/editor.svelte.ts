import { tick } from 'svelte';
import { matchingNames, suggest, withValue } from './exercises';
import { parseLine, type Token } from './parse';
import { history, type Line } from './store.svelte';

type Source = { get: () => Line[]; set: (lines: Line[]) => void };

/** Where the caret goes in a number being adjusted: after its digits, before its unit. */
function afterDigits(token: Token) {
    return token.unit === ':' || token.unit === '@' ? token.end : token.end - token.unit.length;
}

/** One line per set: "Push ups 3x10" and "Pull ups 8,8,7" each become three lines. */
function perSet(text: string): string[] | undefined {
    const { tokens } = parseLine(text);
    const index = tokens.findIndex((token) => token.kind === 'sets');
    if (index < 0) return;
    const sets = tokens[index];
    const list = tokens.filter((token) => token !== sets && token.start >= sets.start && token.end <= sets.end);
    if (list.length)
        return list.map(
            (token) => text.slice(0, sets.start) + text.slice(token.start, token.end) + text.slice(sets.end),
        );
    if (!Number.isInteger(sets.value) || sets.value < 1) return;
    return Array(sets.value).fill(text.slice(0, sets.start) + text.slice(tokens[index + 1].start));
}

/** Keeps each line's planned state with its text while the textarea is edited as one string. */
function carry(before: Line[], texts: string[]): Line[] {
    let head = 0;
    while (head < before.length && head < texts.length && before[head].text === texts[head]) head++;
    let tail = 0;
    while (
        tail < before.length - head &&
        tail < texts.length - head &&
        before[before.length - 1 - tail].text === texts[texts.length - 1 - tail]
    )
        tail++;
    const old = before.slice(head, before.length - tail);
    const changed = texts.slice(head, texts.length - tail).map((text, index) => {
        const match = old.findIndex((line) => line.text === text);
        if (match >= 0) return old.splice(match, 1)[0];
        const edited = old.length === texts.length - head - tail - index ? old.shift() : undefined;
        return edited?.text ? { ...edited, text } : { text };
    });
    return [...before.slice(0, head), ...changed, ...before.slice(before.length - tail)];
}

export class Editor {
    el: HTMLTextAreaElement | undefined;
    focused = $state(false);
    caret = $state(0);
    /** Nothing is selected, so the note draws its caret. */
    collapsed = $state(true);
    /** The token on the caret's line whose number is being adjusted. */
    picked: number | undefined = $state();
    /** Letters were typed into the name, so the row offers names even when the line has numbers. */
    typingName = $state(false);
    /** The line being typed, which earns no trophy until return logs it or the caret leaves it. */
    typed: number | undefined = $state();

    source: Source;
    suggests: boolean;

    constructor(source: Source, { suggests }: { suggests: boolean }) {
        this.source = source;
        this.suggests = suggests;
    }

    get lines() {
        return this.source.get();
    }

    text = $derived(this.lines.map((line) => line.text).join('\n'));

    current = $derived.by(() => {
        let start = 0;
        for (const [index, line] of this.lines.entries()) {
            if (this.caret <= start + line.text.length) return { index, start, line, parsed: parseLine(line.text) };
            start += line.text.length + 1;
        }
        const index = this.lines.length - 1;
        const line = this.lines[index];
        return { index, start: start - line.text.length - 1, line, parsed: parseLine(line.text) };
    });

    /** Names for the row. In a routine, the name already written is left out: tapping it would change nothing. */
    names = $derived(
        this.focused && (this.typingName || !this.current.parsed.tokens.length)
            ? matchingNames(
                  this.current.parsed.name,
                  history().flatMap((day) => day.map((line) => parseLine(line.text).name)),
              ).filter((name) => this.suggests || name !== this.current.parsed.name)
            : [],
    );

    /** Number buttons for the row. Planned numbers can't be adjusted, only done ones. */
    numbers = $derived(
        this.focused && !this.names.length && !this.typingName && !this.current.line.planned
            ? this.current.parsed.tokens.flatMap((token, index) =>
                  token.kind === 'sets' ? [] : [{ token, kind: token.kind, index }],
              )
            : [],
    );

    #inName(text: string, offset: number) {
        const { nameEnd, tokens } = parseLine(text);
        return !tokens.length || offset <= nameEnd;
    }

    #replace(index: number, line: Line) {
        this.source.set(this.lines.map((old, i) => (i === index ? line : old)));
    }

    async #select(position: number) {
        this.caret = position;
        this.collapsed = true;
        await tick();
        this.el?.setSelectionRange(position, position);
    }

    input(event: Event & { currentTarget: HTMLTextAreaElement }) {
        const { value, selectionStart, selectionEnd } = event.currentTarget;
        const { inputType = '', data = '' } = event instanceof InputEvent ? event : {};
        const before = this.current.index;
        this.source.set(carry(this.lines, value.split('\n')));
        this.caret = selectionStart;
        this.collapsed = selectionStart === selectionEnd;
        this.picked = undefined;
        const { index, start, line } = this.current;
        this.typed = index;
        const letter = inputType.startsWith('insert') && /\p{L}/u.test(data ?? '');
        const digit = /\d/.test(data ?? '');
        this.typingName =
            index === before &&
            this.#inName(line.text, selectionStart - start) &&
            (letter || (this.typingName && !digit));
    }

    /**
     * Return logs a planned line as shown and moves on to the next line, and splits a line with sets into
     * one done line per set. Any other return is the textarea's own.
     */
    keydown(event: KeyboardEvent) {
        if (event.key !== 'Enter' || event.isComposing || event.shiftKey) return;
        const { index, line } = this.current;
        const sets = perSet(line.text);
        if (!line.planned && !sets) return;
        event.preventDefault();
        const logged = (sets ?? [line.text]).map((text) => ({ text }));
        const lines = [...this.lines.slice(0, index), ...logged, ...this.lines.slice(index + 1)];
        const next = index + logged.length;
        if (!line.planned || next === lines.length) lines.splice(next, 0, { text: '' });
        this.source.set(lines);
        this.picked = undefined;
        this.typingName = false;
        this.typed = undefined;
        this.#select(lines.slice(0, next + 1).reduce((end, line) => end + line.text.length + 1, -1));
    }

    selectionChange() {
        if (!this.el || document.activeElement !== this.el) return;
        const { selectionStart, selectionEnd } = this.el;
        this.collapsed = selectionStart === selectionEnd;
        if (selectionStart === this.caret) return;
        this.caret = selectionStart;
        this.typingName = false;
        if (this.typed !== this.current.index) this.typed = undefined;
        const token = this.picked === undefined ? undefined : this.current.parsed.tokens[this.picked];
        const offset = this.caret - this.current.start;
        if (!token || offset < token.start || offset > token.end) this.picked = undefined;
    }

    focus() {
        this.focused = true;
    }

    blur() {
        this.focused = false;
        this.typingName = false;
        this.picked = undefined;
        this.typed = undefined;
        if (this.lines.at(-1)?.text) this.source.set([...this.lines, { text: '' }]);
    }

    applyName(name: string) {
        const { index, start, line, parsed } = this.current;
        this.typingName = false;
        if (parsed.tokens.length) {
            this.#replace(index, { ...line, text: `${name} ${line.text.slice(parsed.nameEnd)}` });
            this.#select(start + name.length);
            return;
        }
        const numbers = this.suggests ? suggest(name, history()) : undefined;
        const text = numbers ? `${name} ${numbers}` : name;
        this.#replace(index, numbers ? { text, planned: true, suggested: true } : { text });
        this.#select(start + text.length);
    }

    pick(tokenIndex: number) {
        const { start, parsed } = this.current;
        const token = parsed.tokens[tokenIndex];
        this.picked = tokenIndex;
        this.#select(start + afterDigits(token));
    }

    step(delta: number) {
        if (this.picked === undefined) return;
        const { index, start, line, parsed } = this.current;
        const token = parsed.tokens[this.picked];
        const value = Math.round((token.value + delta) * 100) / 100;
        if (value < 1) return;
        const text = withValue(line.text, token, value);
        this.#replace(index, { ...line, text });
        this.#select(start + afterDigits(parseLine(text).tokens[this.picked]));
    }
}
