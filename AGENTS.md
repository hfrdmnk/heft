# Heft

A notes-style workout log: each day is a page, each line is a logged exercise, and progressive overload is the main principle. Simplicity beats features.

## Layout

- `web/`: the app, a Svelte 5 single-page PWA built with Vite and Bun. Load the `writing-svelte` skill before touching it.
- [`server/`](server/AGENTS.md): Laravel for Go. Serves `web/`'s build from `public/build/` for every client route, and JSON under `/api`.
- `lexicons/`: the atproto lexicons for the records the server keeps in each user's private `page.heft.log` space. They aren't published yet.
- `engine/`: the line parser and progression rules as plain Go. TinyGo compiles it to WebAssembly, so it must not import `encoding/json`, `fmt` or `regexp`.

Bun owns every JavaScript install; never npm. `bun fmt` runs from `web/`, with options in `web/bunfig.toml` and indentation from `.editorconfig`.

## Checks

- `web/`: `bun run check`, `bun run lint`, `bun fmt --check .`, `bun run build`, which runs `engine/build-wasm.sh` first and so needs TinyGo
- `server/` and `engine/`: `gofmt -l .`, `go vet ./...`, `go test ./...`
- `engine/` also: `tinygo test ./...`, and `./build-wasm.sh`, which writes `dist/engine.wasm`
- `engine/catalogue.go` is generated: edit `engine/cmd/catalogue/exercises.ndjson`, then run `go generate ./...` in `engine/`

## Comments

Comment the why, never the what. A comment earns its place only when it records something the code cannot express, such as a constraint, an ordering requirement or a protocol quirk.

## Git

- GitHub is the source of truth and Tangled is a read-only mirror. Ship to GitHub's `main`; `.github/workflows/sync-tangled.yml` mirrors every branch and tag to Tangled, deletions included.
- `scripts/sync-tangled.sh` mirrors by hand when the workflow needs a retry.
