#!/usr/bin/env bash
set -euo pipefail

if ! command -v vhs >/dev/null 2>&1; then
    echo "Error: 'vhs' (Charm VHS) is not installed. Install it via 'brew install vhs'." >&2
    exit 1
fi

PATH="$PWD:$PATH" vhs doc/laravel-cli.tape
PATH="$PWD:$PATH" vhs doc/demo.tape
