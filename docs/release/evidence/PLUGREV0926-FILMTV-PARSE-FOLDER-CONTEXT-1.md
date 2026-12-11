# PLUGREV0926-FILMTV-PARSE-FOLDER-CONTEXT-1 (CORE-0204)

The filmtv parser now reads folder context, editions and stacked parts, and the scorer
no longer auto-applies a short title that is a few whole words of a longer one.

## Changes

- `parse.go`
  - A film folder named `Title (Year)` supplies the year and spelling for a file named for
    the same film, and the title for a generic name (`video`, `movie`, a bare `cd1`).
  - Library, season and extras folders are never film folders, so extras keep their own
    name and take no year.
  - A `{edition-...}` tag on the file or folder, or a ` - Director's Cut` suffix, fills
    `VersionLabel`. That is the SDK v0.7.4 field for editions, so there is no schema change.
  - Trailing `cdN`, `dvdN`, `discN`, `diskN`, `partN` and `ptN` markers set
    `PartGroup` to the folder and `Index` to the part number, the convention core's scan
    already groups by.
  - A `part` marker stacks only when a year or the film folder bounds the title, so
    "Deathly Hallows Part 1 (2010)" keeps its title.
  - A bare 1-3 digit name in a season folder is that episode.
- `score.go`
  - Containment is whole-word: "Alien" is no longer contained in "Aliens".
  - A containment covering less than 4/5 of the longer title's words takes a 0.2 penalty.
    Even with an exact year it tops out at 0.695, below the 0.75 auto-apply bar.

## New corpus families

- `parsecorpus_test.go` (TestParseCorpus) adds 20 cases:
  - Folder context:
    - `Movie (2010)/Movie (2010) - Director's Cut.mkv`
    - a generic `video.mkv`
    - lowercase and scene-noise names
  - Edition tags on the file, on the folder, and with no folder.
  - Stacks: `cd1`/`cd2`, `part1`, a bare `disc2`, and `Part.2` under a matching folder.
  - Extras and Featurettes folders.
  - A season folder holding `03.mkv`.
  - Negatives:
    - `Deathly Hallows Part 1 (2010)`
    - `Part 2 (2010)`
    - `In the Cut (2003)`
    - a different film inside a film folder
    - `Downloads/video.mkv`
- `matchcorpus_test.go` adds TestMatchCorpusAutoApply. It resolves every case with the
  floor at `AutoApplyThreshold` (0.75) and fails on any false auto-apply. Its families:
  - `short-title-substring`:
    - It / It Follows, with and without a year
    - Heat / The Heat
    - Toy Story / Toy Story 3
    - Star Wars / The Force Awakens
    - Matrix / The Matrix Revolutions
    - Alien / Aliens
    - It Follows against an "It" candidate
    - Positives: a near-complete containment and an exact short title
  - `folder-context`
  - `editions-and-parts`
- `conformance_test.go` adds score cases for:
  - partial containment with a year
  - It vs It Follows
  - near-complete containment
  - a substring inside a word

## Auto-apply precision at 0.75 (TestMatchCorpusAutoApply corpus, 16 cases)

| Code | Correct auto-applies | False auto-applies | Missed | Precision |
|---|---|---|---|---|
| Before: origin/main 6d54d21 | 7 | 6 | 3 | 7/13 = 0.54 |
| After | 10 | 0 | 0 | 10/10 = 1.00 |

The 6 false auto-applies on the old code:
- It -> It Follows
- Heat -> The Heat
- Toy Story -> Toy Story 3
- Star Wars -> The Force Awakens
- Alien -> Aliens
- It Follows -> It

The 3 misses on the old code:
- `Inception (2010)/video.mkv`
- `Dune (2021)/dune.mkv`
- `The Grand Adventure (2010)/...Part1.mkv`

The existing TestMatchCorpusPrecision (floor 0.5) still passes. TestParseCorpusAutoMatchRate
is 134/137 (0.978) against the 0.89 target.

## Commands (macOS, Go from go.mod, GOWORK unset)

| Command | Exit |
|---|---|
| `go test ./... -count=1` | 0 |
| `go test -count=1 -run 'TestParseConformance\|TestScoreConformance\|TestMatchCorpus$\|TestMatchCorpusPrecision\|TestMatchCorpusAutoApply\|TestParseCorpus' -v .` | 0 |
| `golangci-lint run ./...` | 0 |
| `gofmt -l .` (empty output) | 0 |
| TestMatchCorpusAutoApply against origin/main 6d54d21 code (before measurement) | 1 |

`script/gate.sh` was not run: the landing used scoped checks.
