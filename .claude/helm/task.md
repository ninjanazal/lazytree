# Add an `f` shortcut that runs git fetch on demand in lazytree

<goal>Let the user trigger a `git fetch` on demand with the `f` key in lazytree, instead of waiting for the 60s background tick. Fetch is the only way new remote commits appear, so a manual trigger removes the wait.</goal>
<context>
  - internal/ui/app.go:195-221 `fetchCmd`: runs `git.Fetch`, compares refs fingerprint, returns `MsgFetchResult{Err|Changed,RefsByHash}`. Reuse it; don't write a second fetch path.
  - internal/ui/app.go:452-473: `MsgFetchTick` starts a fetch if `!m.fetchInFlight` and reschedules via `scheduleFetchTick()` (app.go:161-168, bumps `fetchSeq`, sets `nextFetchAt`). `MsgFetchResult` clears `fetchInFlight`, reloads commits when `Changed`, and swallows errors silently.
  - internal/ui/app.go:772 `case key.Matches(msg, keys.Head)` in the log key handler is where a new case goes. `m.mode == modeZen` returns early at ~app.go:596, so zen ignores it.
  - internal/ui/actions.go:15-49: `m.flash(text)` shows a 2s footer message; used by `y`/`o`.
  - internal/ui/keys.go: add `Fetch` binding (key `f`, help "fetch now"), add it to `helpGroups()` (keys.go:147, a test enforces help completeness) and to `bindingTargets()` as action `fetch` (keys.go:194). `ApplyKeys` rejects conflicting keys; `f` is currently unbound.
  - internal/ui/contract_test.go:14: golden list of `[keys]` action names. Adding `fetch` is a deliberate, additive contract change, so update this list.
  - README.md:~107 key table and README.md:162 "Actions" list; CHANGELOG.md `[Unreleased]` section.
  - CLAUDE.md: the Obsidian vault is generated from scripts/vault/pages/page_*.py; edit the page sources (find with `grep -rn toggle_remotes scripts/vault`) and run `make vault`; never hand-edit the .md drawings.
  - Decisions already made:
    - A failed manual fetch flashes the error (`fetch failed: <reason>`). Background ticks stay silent.
    - `f` works even when `fetch_interval = "off"`.
    - After a manual fetch, the background countdown restarts (next automatic fetch is a full interval later). When the interval is off, nothing is scheduled.
    - Read-only tool: fetch only, no pull/checkout.
</context>
<task>
  1. Add the `Fetch` binding, help entry (group "Commits" or "View", your call) and `fetch` action name in keys.go.
  2. Mark manual fetches so their result can be told apart: e.g. a `Manual bool` on `MsgFetchResult` (messages.go:45), set by a `fetchCmd` variant or parameter.
  3. Handle `f` in the log key handler: if `m.fetchInFlight`, flash "fetch already running" and do nothing else. Otherwise set `fetchInFlight = true`, flash "fetching…", restart the countdown via `scheduleFetchTick()` (this invalidates the pending tick and resets `nextFetchAt`; confirm it is a no-op when `fetchEvery <= 0`), and return the fetch cmd batched with the flash cmd.
  4. In the `MsgFetchResult` handler, for a manual result: on error flash `fetch failed: <err>` (trim to one line, since the footer is clipped to width); on success with `Changed` flash "fetched, updated" (the reload already follows); on success without change flash "already up to date". Non-manual results keep today's behaviour exactly.
  5. Update contract_test.go golden list, README key table + Actions list, CHANGELOG `[Unreleased]` (Added), and the vault page sources + `make vault`.
  6. Tests (testing level is light, so risky logic only), in internal/ui/app_test.go next to the existing fetch tests: (a) `f` while `fetchInFlight` starts no second fetch; (b) `f` with `fetchEvery == 0` still returns a fetch cmd and schedules no tick; (c) a manual `MsgFetchResult{Err: ...}` sets a flash and clears `fetchInFlight`, while a non-manual error leaves the flash empty.
</task>
<constraints>
  Scope: internal/ui/{keys.go,app.go,messages.go,app_test.go,contract_test.go}, README.md, CHANGELOG.md, scripts/vault/pages/* and the files `make vault` regenerates. Everything else is read-only.
  Don't: add dependencies; change `fetch_interval` semantics or the config schema; change background-fetch error handling; touch the already-modified `LazyTreeObsidian/Overview/06 Roadmap.md` by hand (only regenerate via `make vault` if it is a generated page, and report if that overwrites the user's uncommitted edit; if it would, stop and ask); commit or push.
  Style: Conventional Commits are handled later by helm:commit. Comments explain why, as in the surrounding code. Views stay non-blocking; `View()` does no I/O. Keep every rendered line within the terminal width (the flash text must truncate).
</constraints>
<acceptance>
  - [ ] `make check` exits 0 (lint + tests + cross-compile); `FAST` Docker matrix is not required
  - [ ] `go test ./internal/ui/... -run 'Fetch|Keys|Contract|Help'` passes, including the new tests
  - [ ] Pressing `f` in `make demo` shows "fetching…" in the footer and the fetch bar fills; pressing `f` again before it finishes shows "fetch already running" (or state honestly if this could not be run)
  - [ ] `?` overlay lists `f  fetch now`, and `TestNarrowTerminals` still passes
  - [ ] `git diff --stat` touches only the scope above; `06 Roadmap.md` unchanged by this task
</acceptance>
<stop>
  Stop and report, don't guess, when: a check still fails after 2 fix attempts · 2 turns with no new evidence · `make vault` would overwrite the user's uncommitted edit to `06 Roadmap.md` · the change needs files outside scope.
</stop>
<output>Summary of at most 5 lines; files changed with path:lines; the commands run and their results (`make check` output tail); anything not verified (e.g. the manual demo check); open questions.</output>
<assumptions>
  - Key is `f`, remappable as action `fetch` under `[keys]`.
  - Flash texts: "fetching…", "fetch already running", "fetched, updated", "already up to date", "fetch failed: <reason>".
  - `f` is ignored in zen mode and while typing in search (existing handler order), and works in split and popup views wherever the log key handler runs.
  - Vault pages are updated because the project memory asks to keep the Obsidian drawings in step when an item lands.
  - Fetch uses the existing `git.Fetch` (all remotes, existing timeout and non-interactive env).
</assumptions>
