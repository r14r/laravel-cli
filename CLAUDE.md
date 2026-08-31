# CLAUDE.md Guidelines for laravel-cli

## Build & Run Commands
- Run syntax check: `just check`
- Build native binary: `just build`
- Run direct local code: `just run [args]`
- Install standalone binary: `just install`
- Clean build caches & binaries: `just clean`

## Versioning & Release Rules
- **MANDATORY PROCEDURE**: After every single code modification, you **must** ask the user whether the version number should be increased and clarify which semantic version level to bump:
  - **Major** (e.g. `2.0.0` - backward-incompatible changes)
  - **Minor** (e.g. `1.1.0` - new features or enhancements)
  - **Bugfix / Patch** (e.g. `1.0.3` - bug fixes or optimizations)
- Version definitions are stored and must be updated in:
  - `config.go` (`DefaultVersion = "x.y.z"`)
