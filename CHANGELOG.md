# Changelog

All notable changes to lazytree. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project
follows [Semantic Versioning](https://semver.org/) from 1.0.0 on (see the
README "Compatibility" section for what is covered).

## [Unreleased]

### Fixed
- Zen mode with a tree taller than the screen now follows the growth from oldest to newest and stays on the newest commits instead of clipping them off.

### Added
- `f` fetches on demand (works even with `fetch_interval = "off"`); the result is flashed in the footer. Remappable as the `fetch` action.
- `lazytree update` replaces the binary with the latest Linux release (sha256 verified against `checksums.txt`). At startup lazytree checks for a newer release in the background and shows a footer notice; set `update_check = false` to disable it.

## [1.0.0] - 2026-10-15

First public release. Highlights since the initial commits:

### Added
- Stability contract: golden tests pin the `[keys]` action names, `[colors]` names,
  config file keys and CLI flags; README "Compatibility" section.
- Release archives are Linux only (amd64, arm64); the README documents building from source on macOS and Windows.
- `make help` groups targets by purpose, in color (`NO_COLOR=1` disables it).
- Branch/merge graph with incremental lane layout, streaming `git log`, and
  a live diff pane (inspector header, line numbers, syntax highlighting).
- Search (`/`, with `g:`/`s:`/`p:` git-side prefixes), `n`/`N`, jump to HEAD,
  parent/child navigation, numbered merge parents (`1`-`9`), mouse support.
- Zen mode, split view on wide terminals, copy hash (`y`), open in `$EDITOR` (`o`).
- Config file with `[keys]`, `[colors]`, ref filters and fetch interval.
- Stash shown as a `stash` pill with git's helper commits folded away.
- Safe background fetch (non-interactive, never prompts for credentials).
- "Terminal too small" message below the minimum size.

### Fixed
- README listed a non-existent `split` action for `[keys]`; `v` is a fixed binding.
- Repository detection in worktrees, submodules and bare repos.
- Errors carry git's stderr; non-fatal errors show as a footer banner.
