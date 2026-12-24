## ADDED Requirements
### Requirement: Film and TV ingestion integrity
The plugin SHALL reject unsupported Trakt identities and unmatched submissions, bound NFO depth and node counts, expose episode air dates, and read committed SQLite WAL updates.

#### Scenario: Multiple episodes share a sidecar
- **WHEN** episode roots specify different US certifications and positive runtimes
- **THEN** hydration uses the strictest certification and the sum of the runtimes.

#### Scenario: Identification hits an XML limit
- **WHEN** a sidecar exceeds the hydration depth or element count limit
- **THEN** identification discards all hints from that sidecar, including earlier IDs.

### Requirement: National versions of series
Episode matching SHALL recognize parenthesized and bare uppercase country qualifiers on both parsed and candidate titles. Conflicting explicit countries SHALL prevent automatic application.

#### Scenario: Matching year and ordinals with different countries
- **WHEN** the filename names the US version and the candidate ends in `UK` or `(UK)`
- **THEN** the candidate stays below the automatic application threshold even with matching year, season and episode.

### Requirement: Scoped sidecars and provider policy
The plugin SHALL confine NFO reads to the media directory, allowing identification to consult the immediate show directory above a season. It SHALL exclude adult AniList results from searches and direct lookups and prefer the strictest recognized US certification within each TMDB release priority.

#### Scenario: Unrelated identification evidence
- **WHEN** a higher ancestor contains a show sidecar or a sidecar links outside its directory
- **THEN** those files supply no provider identifiers.

#### Scenario: Conflicting theatrical ratings
- **WHEN** US theatrical releases include G and R
- **THEN** the policy certification is R regardless of response order.

### Requirement: Stable library imports
The Plex compatibility reader SHALL emit the latest playback state once per distinct path in binary path order. Account-specific reads SHALL keep accounts separate. Library-wide memberships SHALL survive an empty account list.

#### Scenario: Resuming across a shared GUID
- **WHEN** multiple accounts watched the same file and the import resumes after that file
- **THEN** the next item is the next distinct path.

#### Scenario: No source accounts
- **WHEN** a library with collections has no source accounts
- **THEN** requested memberships appear once under the unnamed source key `#`.
