# AGENTS.md — Beamfall Film & TV

Film and TV plugin for [Beamfall Core](https://github.com/beamfall/core): recognizes, matches and organizes movies and shows, imports libraries and watch history from Plex, Emby, Jellyfin, Trakt and NFO sidecars, and scrobbles to Trakt.

> **This file is canonical.** `CLAUDE.md` is a symlink to it — edit `AGENTS.md`, never maintain a
> second copy.

> **Documentation:** keep public docs in `README.md`, `CONTRIBUTING.md`, `SECURITY.md` and this file.
> When this repo is checked out inside the Beamfall multi-repo workspace, also follow that workspace's
> `DOCUMENTATION-GOVERNANCE.md` before adding, moving, or archiving any doc.

Use normal repo-local CLI and shell tools.

## Layout

- `parse.go`, `score.go` — filename parser and match scorer; `bundle.go` — plugin bundle.
- `nfotree.go`, `internal/mediaimport/` — NFO and artwork import; `internal/foreignimport/`.
- `trakt.go`, `trakt_scrobble.go`, `sources.go` — Trakt import/scrobble and metadata sources.
- `*corpus_test.go`, `conformance_test.go`, `*_fuzz_test.go` — conformance vectors and fuzz.
- `tools/` — pinned tool module; `script/gate.sh`, `.github/workflows/`, `testing/` — gate and CI.

## Build and test

- `go test ./...` — unit tests plus the plugin SDK conformance runners (`sdktest`).
- `script/gate.sh` — default local gate includes test-depth contracts, per-package coverage, govulncheck (pinned `tools/` module), gofmt, vet, golangci-lint.
  Requires `golangci-lint` and `python3` on `PATH`.
- Run `script/gate.sh race` separately. For bounded parser fuzzing, run
  `FUZZ_PACKAGE=. FUZZ_TARGET=FuzzParseFilename script/gate.sh fuzz`. See the matrix in
  `.github/workflows/conformance.yml` for other package and target pairs.
- `.github/workflows/conformance.yml` runs the same checks in CI against the pinned plugin SDK, plus
  a race job and a bounded fuzz job. Keep the local gate and the workflow in step.
- Per-package coverage floors live in `testing/coverage-floor.json`; raise them with new tests, do
  not lower them to pass the gate.

## Conventions

- Plugins require a tagged SDK version in `go.mod`; never commit a `replace` for
  `github.com/beamfall/plugin-sdk` (an uncommitted `go.work` is fine for local cross-repo work).
- Format with `gofmt`; the lint rule set is `.golangci.yml`, shared verbatim across Beamfall plugin
  repos — do not fork it per plugin.
- Plugins are pure Go metadata providers built on `github.com/beamfall/plugin-sdk`; keep the
  dependency set minimal and the public behavior covered by conformance vectors.
- `nfotree.go` and `internal/mediaimport/nfo.go` deliberately split literals such as `"movie.nfo"`
  into `"mo" + "vie..."` to avoid a vocabulary scanner. Grep for `movie.nfo` before "fixing"
  them back into a single literal.

## Preview first

For routine edits, implement the request, run the smallest useful check and put the result
on an isolated preview or test device. Give the owner the link or build and a short test
step immediately. Iterate there. Fix small in-scope bugs directly without a separate ticket,
review, PR, preflight or full gate per edit. Track unresolved work in the existing queue.
Use fresh or isolated data and read-only source media. Check security, authentication,
destructive operations, migrations and contracts before exercising them.
Batch accepted changes for integration. Use scoped checks where permitted and reserve
required full gates for the combined head, high-risk changes and releases. A preview
never supplies a merge receipt. Existing spec, signing and release rules still apply.

## Corvint context

Before editing, read `corvint context --path <path>` or `corvint impact <path>...`; before choosing tests,
run `corvint affected --base <origin/main sha>`. **Integration verification:** `script/gate.sh`.

## Contributing and license

- Licensed under the GNU AGPL v3 (`LICENSE`). Preserve license headers and third-party notices.
- External contributions need an accepted Beamfall Contributor License Agreement first: see
  `CONTRIBUTING.md` and `CLA.md`. Report vulnerabilities as described in `SECURITY.md`, not in
  public issues.

## Spec-driven changes (OpenSpec)

New or changed behaviour needs an OpenSpec change in `openspec/changes/<id>/` committed before the
code: `proposal.md` (naming its `CORE` ticket), the spec delta and `tasks.md`. A fix that restores an
existing requirement or ADR cites it instead. Tickets stay the work queue; `tasks.md` is a
checklist. Existing ADRs and `docs/` stay canonical; do not backfill specs. Run
`openspec validate --all --strict` before review and `openspec archive <id>` after landing, before
completing the ticket. Agent commands are generated per checkout with `openspec update`. The
workflow is specified in beamfall/core, `openspec/changes/adopt-openspec/`.

**`script/gate.sh` takes the machine gate slot** (CORE-1470): a full gate runs its slot contract test
(`script/gate_slot_test.sh`) and gofmt first, then queues for core's machine-wide gate slot
(`../beamfall/script/gate-slot.py`, or `$CORE_REPO`), so one full gate runs on the machine at a time
across repositories. A waiting gate prints the holder and its queue position;
`BEAMFALL_GATE_SLOT_NOWAIT=1` exits 69 with `GATE_SLOT_BUSY` instead, and
`python3 ../beamfall/script/gate-slot.py --status` shows the queue. Named steps and self-test runs do
not queue. Without a core checkout the gate says so and runs without the slot.
