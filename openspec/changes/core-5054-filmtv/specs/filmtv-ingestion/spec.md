## ADDED Requirements
### Requirement: Film and TV ingestion integrity
The plugin SHALL reject unsupported Trakt identities and unmatched submissions, bound NFO depth and node counts, expose episode air dates, and read committed SQLite WAL updates.

#### Scenario: Multiple episodes share a sidecar
- **WHEN** episode roots specify different US certifications and positive runtimes
- **THEN** hydration uses the strictest certification and the sum of the runtimes.
