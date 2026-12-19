#!/usr/bin/env sh
set -eu

cd "$(dirname "$0")"
mkdir -p dist

# -gc=precise is required: the default conservative GC grew memory to 512 MiB over 200k parse_line calls.
tinygo build -target wasm-unknown -opt=z -no-debug -panic=trap -scheduler=none -gc=precise -o dist/engine.wasm ./cmd/wasm
