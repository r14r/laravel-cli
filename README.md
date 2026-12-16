# laravel-cli

**Staging, optimization, and remote deployment utility for Laravel applications.**

Current release: **2.3.6**

Laravel CLI coordinates environment context compilation, Vite frontend bundles auditing, storage skeletons initialization, and package composition prior to remote sync:

```text
.env.{environment} + .env.common  → resolved .env config matrix
public/build                     → audited Vite assets (checked for local server host leaks)
composer.json + composer.lock    → isolated package optimization (composer install)
../app.dist/                     → staged production payload
```

Remote target deployment is executed through high-speed **Rsync** synchronization over SSH or pure secure **SFTP** transport.

---

## CLI syntax

All invocations use one canonical grammar:

```bash
laravel-cli --<action> --<parameter> --<parameter>
```

Specify exactly one primary action flag (`--build`, `--deploy`, `--clear-cache`, or `--prepare`). Value-bearing selectors and flags configure the runtime execution. Examples:

```bash
# Compile local workspace dynamically into staging folder
laravel-cli --build --env prod

# Deploy staged distribution to target host using Rsync transport
laravel-cli --deploy --domain example.com --env prod

# Dry-run deployment without changing the remote host
laravel-cli --deploy --domain example.com --env prod --sandbox

# Deploy a specific directory subset via secure SFTP
laravel-cli --deploy --domain example.com --env prod --transport sftp --folder storage/app/public

# Purge logs and rebuild framework cache fragments locally
laravel-cli --clear-cache
laravel-cli --prepare --env prod
```

---

## What changed in 2.3.6

### Native Go implementation
Laravel CLI has been completely rewritten from Python to Go. It builds into a single, dependency-free static binary, eliminating the need for Python virtual environments (`.venv`), interpreter overhead, or package dependency resolution on target machines.

### VHS Tape recordings
Added Charm [VHS](https://github.com/charmbracelet/vhs) automation support:
- `doc/laravel-cli.tape` and `doc/demo.tape` render terminal preview GIFs showing basic usage, version checks, and dry-run deployment runs.
- Execute `just doc` to compile the local binary and render all demonstration animations automatically.

### Simplified scripting entrypoints
Multi-line build, installation, and document rendering pipelines in the `justfile` have been modularized into independent shell scripts under `justfile.scripts/` to ensure a clean, maintainable workspace.

---

## Project layout

Modular design layout:

```text
/usr/local/bin/laravel-cli    # installed compiled static binary
project/
├── lib/
│   ├── config/
│   │   └── config.go         # default values, exclude patterns, structures
│   ├── utils/
│   │   └── utils.go          # console formatting and subprocess command runners
│   ├── builder/
│   │   └── builder.go        # configuration merging and Vite compiler pipelines
│   └── transport/
│       └── transport.go      # SSH configuration, SFTP uploads, and Rsync calls
├── doc/
│   ├── laravel-cli.tape      # Charm VHS tape for CLI animation
│   └── demo.tape             # Charm VHS tape for general onboarding
├── justfile.scripts/
│   ├── bump-version.sh       # interactive version bumping script
│   ├── install.sh            # native installer helper script
│   └── generate-doc.sh       # Charm VHS tape compilation helper
├── main.go                   # flag parser and execution entrypoint orchestrator
├── go.mod / go.sum           # Go package registry and checksum locks
├── justfile                  # workflow automation recipes
├── CLAUDE.md                 # build guidelines and release procedures
└── README.md                 # project documentation
```

---

## INSTALL

### Prerequisites

To compile from source, you need **Go** (version 1.27 or higher), **Rsync**, and the **Just** task runner (optional, but recommended).

### Build and install from source

The build and installation pipeline is defined inside the project `justfile`:

```bash
# Run syntax/vet checks
just check

# Compile local binary
just build

# Install binary to /usr/local/bin
just install
```

Verification of installation:

```bash
laravel-cli --version
```

### Manual Compilation

If you do not use `just`, compile and install the executable manually:

```bash
# Compile static executable
go build -o laravel-cli

# Install to system path
mv laravel-cli /usr/local/bin/
chmod +x /usr/local/bin/laravel-cli
```

---

## QUICKSTART

Verify the installation of `laravel-cli` is operational:

```bash
laravel-cli --version
```

### 1. Stage local package build
Build the deployment target payload for the production environment:

```bash
laravel-cli --build --env prod
```

During this sequence, Laravel CLI:
1. Merges `.env.prod` and `.env.common` into `.env` to compile the configuration matrix.
2. Clears active framework caches locally via `artisan optimize:clear`.
3. Auto-detects package managers (`pnpm`, `yarn`, `npm`), installs frontend dependencies, runs Vite compilations, and audits output assets for localhost server leaks.
4. Gathers artisan binaries, composer manifests, configurations, databases, and resources.
5. Runs a clean production Composer install (`--no-dev --prefer-dist --no-interaction --optimize-autoloader --classmap-authoritative --no-progress`) in `../app.dist`.
6. Prunes known non-runtime vendor artifacts (package-root test suites, documentation, examples, benchmarks and development config) **only in staged `../app.dist/vendor`**, preserving PHP runtime files, Composer metadata, package licenses and translations. The original workspace `vendor/` remains unchanged.

### 2. Deploy staged application
Deploy the compiled distribution package to the production host:

```bash
laravel-cli --deploy --domain example.com --env prod
```

By default, this synchronizes files using Rsync over SSH, automatically creates runtime directories (like `bootstrap/cache`, `storage/logs`) on the target machine, and updates remote artisan configurations, routes, and views.

### 3. Deploy via SFTP
If the remote target does not support Rsync or SSH execution, run the deployment sequence using secure SFTP:

```bash
laravel-cli --deploy --domain example.com --env prod --transport sftp --target user@ssh.strato.de
```

### 4. Video Recording Generation
To render the documentation recordings using Charm [VHS](https://github.com/charmbracelet/vhs):

```bash
# Generate preview animations
just doc
```

This will run the vhs compiler scripts and output updated `doc/laravel-cli.gif` and `doc/demo.gif` animations.

---

## Command Reference

| Flag | Type | Description |
|---|---|---|
| `--build` | Boolean | Compile workspace dynamically into `../app.dist` |
| `--deploy` | Boolean | Deploy compiled package to remote root |
| `--clear-cache` | Boolean | Clear and build all Laravel caches locally |
| `--prepare` | Boolean | Prepare environment files and clear caches/logs locally |
| `--env` | String | Target environment: `dev`, `prod`, or `test` |
| `--domain` | String | Domain name of the target host (used to build remote paths) |
| `--transport` | String | Transport mechanism: `rsync` (default) or `sftp` |
| `--target` | String | Remote SSH/SFTP target (e.g., `user@ssh.strato.de`) |
| `--port` | Integer | SFTP/SSH port (default: `22`) |
| `--source` | String | Custom source directory (defaults to `../app.dist`) |
| `--dest` | String | Append specific subfolder destination on remote target |
| `--folder` | String | Deploy only a specific subfolder path (e.g., `storage/app/public`) |
| `--skip-frontend` | Boolean | Skip Vite/npm asset compilation during build |
| `--force-rebuild`| Boolean | Force rebuild/compilation before deployment |
| `--sandbox` | Boolean | Run in sandbox (dry-run) mode |
| `--verbose` | Boolean | Enable verbose output |
| `--debug` | Boolean | Enable detailed debug logs |
| `--quiet` | Boolean | Suppress progress output |
| `--exclude` | List | Repeatable custom file/folder patterns to exclude |
| `--exclude-type` | List | Exclude types (defaults to `laravel`, supports `django`, `vue`, etc.) |
| `--no-confirm` | Boolean | Skip verification prompts during SFTP uploads |
| `--build-dist` | Boolean | Only deploy the build app to dist (uses 'dist' as remote destination folder) |


## File-count optimization

The production build now removes safe-to-discard package development files *after* Composer install:

```bash
laravel-cli --build --env prod
find ../app.dist/vendor -type f | wc -l
laravel-cli --deploy --env prod --domain example.com --sandbox
```

A deployment without an existing distribution automatically builds one. Use `--force-rebuild` after updating dependencies. File reduction happens in the distribution itself, not only in the upload stream.

**Existing server files:** Rsync uses `--delete` for files tracked by the upload set, but excluded paths are protected by default. Existing development files inside `vendor/` that have been pruned locally will be deleted on a subsequent normal Rsync deployment, unless explicitly excluded. SFTP uploads do not delete remote files; clean an old deployment separately if necessary.

**Do not prune** your development `vendor/` tree or blanket-delete recursively named `Test`, `Resources` or `Lang` directories; packages may use these at runtime.
