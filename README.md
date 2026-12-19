# Heft

A workout log that works like a notebook. Each day is a page, each line is an exercise, and the app reads what you wrote and suggests what to lift next.

| Folder | What it is |
| --- | --- |
| [`web/`](web) | The app: a Svelte 5 PWA built with Vite and Bun |
| [`server/`](server/AGENTS.md) | Laravel for Go. Serves the built app and the API under `/api` |
| [`engine/`](engine) | Go package that reads lines and decides progression. The server imports it, and TinyGo compiles it to WebAssembly for the app |

## Development

Run `.agents/setup` once to install Go, TinyGo, Bun and Postgres. Then start the Go server and the Vite dev server together:

```sh
cd web && bun run dev
```

Vite serves the app and forwards `/api` to the Go server on port 8000.

## Git

[GitHub](https://github.com/hfrdmnk/heft) is the source of truth; [Tangled](https://tangled.org/dominikhofer.me/heft) is a read-only mirror. `.github/workflows/sync-tangled.yml` mirrors every branch and tag on each push and deletion, using the `TANGLED_SSH_KEY` Actions secret. Run `scripts/sync-tangled.sh` to mirror by hand.
