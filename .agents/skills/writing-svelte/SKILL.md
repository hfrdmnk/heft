---
name: writing-svelte
description: Writes and reviews Svelte 5 components and .svelte.ts modules in web/, with the official Svelte docs and autofixer. Use when creating or editing anything under web/src.
---

# Writing Svelte

`web/` is a Svelte 5 single-page app built with Vite and Bun. It is not SvelteKit: there are no `+page` files, load functions or server routes. The Go server in `server/` owns every backend route under `/api`.

## Use the Svelte MCP server

This skill connects the official Svelte MCP server. Your memory of Svelte mixes Svelte 4 and Svelte 5, so check before you write:

- Call `list-sections`, then `get-documentation` for the sections you need.
- Run `svelte-autofixer` on every component you write or change, and repeat until it reports no issues.

## Rules

- Runes only. `svelte.config.js` sets `runes: true`, so `export let` and `$:` fail to compile, and `bun run check` fails on the warning for `on:click`. Use `$props`, `$state`, `$derived` and `onclick`.
- Compute values with `$derived`. Change state in event handlers, not in reaction to other state.
- `$effect` is linted. Use it only to sync with something outside Svelte, such as a browser API or a third-party library, and disable `no-restricted-syntax` on that line with the reason.
- Shared state lives in `.svelte.ts` modules that export a `$state` object or a class with `$state` fields.

## Checks

Run from `web/`: `bun run check`, `bun run lint`, `bun fmt --check .` and `bun run build`.
