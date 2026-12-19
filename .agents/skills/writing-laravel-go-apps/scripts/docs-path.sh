#!/usr/bin/env sh
set -eu

cd "$(dirname "$0")/../../../../server"
go list -m -f '{{.Dir}}/docs' go.laravel.com
