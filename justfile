set shell := ["bash", "-eu", "-o", "pipefail", "-c"]

APP := "laravel-cli"
INSTALL_ROOT := "/usr/local/bin"
INSTALL_TARGET := INSTALL_ROOT + "/" + APP

# Show available commands
help:
    @just --list

# Run CLI locally from source
run *args:
    go run . {{args}}

# Run syntax/vet checks
check:
    go vet ./...

# Show package version information
run-version: build
    ./{{APP}} --version

# Interactively increment package version
bump-version:
    #!/usr/bin/env bash
    set -euo pipefail
    CURRENT_VERSION=$(grep -oE 'DefaultVersion\s*=\s*"[^"]+"' config.go | cut -d'"' -f2)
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
        python3 -c "import re, sys; p = 'config.go'; c = open(p).read(); open(p, 'w').write(re.sub(r'(DefaultVersion\s*=\s*\")[^\"]+(\")', r'\g<1>' + sys.argv[1] + r'\g<2>', c))" "$NEW_VERSION"
        echo "Version updated in config.go to $NEW_VERSION"
    else
        echo "No version bump requested."
    fi

# Build native binary
build:
    go build -o {{APP}}

# Install binary to INSTALL_ROOT
install: build
    mkdir -p {{INSTALL_ROOT}}
    cp -f {{APP}} {{INSTALL_TARGET}}
    chmod +x {{INSTALL_TARGET}}
    echo "Installed Go version to {{INSTALL_TARGET}}"
    @{{INSTALL_TARGET}} --version

# Clean generated binary/caches
clean:
    rm -f {{APP}}
    go clean
