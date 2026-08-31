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
    @./justfile.scripts/bump-version.sh

# Build native binary
build:
    go build -o {{APP}}

# Install binary to INSTALL_ROOT
install: build
    @./justfile.scripts/install.sh "{{APP}}" "{{INSTALL_ROOT}}"

# Generate documentation GIFs from VHS tape files
doc: build
    @./justfile.scripts/generate-doc.sh

# Clean generated binary/caches
clean:
    rm -f {{APP}}
    go clean
