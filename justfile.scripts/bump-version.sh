#!/usr/bin/env bash
set -euo pipefail

CURRENT_VERSION=$(grep -oE 'DefaultVersion\s*=\s*"[^"]+"' lib/config/config.go | cut -d'"' -f2)

if command -v ask-version-increment >/dev/null 2>&1; then
    ASK_BIN="ask-version-increment"
elif [ -x "/Users/Shared/CLOUD/DeveloperTools/bin/ask-version-increment" ]; then
    ASK_BIN="/Users/Shared/CLOUD/DeveloperTools/bin/ask-version-increment"
else
    echo "Error: ask-version-increment not found in PATH or /Users/Shared/CLOUD/DeveloperTools/bin" >&2
    exit 1
fi

NEW_VERSION=$($ASK_BIN "$CURRENT_VERSION")

if [ -n "$NEW_VERSION" ] && [ "$NEW_VERSION" != "$CURRENT_VERSION" ]; then
    python3 -c "import re, sys; p = 'lib/config/config.go'; c = open(p).read(); open(p, 'w').write(re.sub(r'(DefaultVersion\s*=\s*\")[^\"]+(\")', r'\g<1>' + sys.argv[1] + r'\g<2>', c))" "$NEW_VERSION"
    echo "Version updated in lib/config/config.go to $NEW_VERSION"
else
    echo "No version bump requested."
fi
