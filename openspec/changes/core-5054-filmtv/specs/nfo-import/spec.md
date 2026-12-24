## MODIFIED Requirements

### Requirement: The NFO reader keeps what parsed

The reader SHALL keep every element it decoded before a malformed or truncated point, and SHALL
decode an ISO-8859-1 or Windows-1252 file according to its XML encoding declaration. The hydration
plan SHALL NOT be built from such a partial read.

#### Scenario: A truncated NFO

- **WHEN** an NFO ends in the middle of its actor list
- **THEN** the plan is unreadable and carries no values

#### Scenario: A Latin-1 NFO

- **WHEN** an NFO declares `encoding="ISO-8859-1"` and its title holds Latin-1 accented bytes
- **THEN** the plan's title holds the same characters as UTF-8

### Requirement: A failed read is distinct from no sidecar

The plan SHALL be marked unreadable when the sidecar exists but cannot be opened or read, when it
is larger than the read limit, when it changes while it is read, when it holds an XML syntax error
or is truncated, or when it exceeds the XML depth or element limit. An unreadable plan carries no
values and no signature. A sidecar whose text holds no XML element at all (a bare provider URL) is a
readable sidecar with no metadata.

#### Scenario: Permission denied

- **WHEN** a media file's NFO exists but cannot be opened
- **THEN** the plan is unreadable, not empty

#### Scenario: An oversized NFO

- **WHEN** a well-formed NFO is larger than the read limit
- **THEN** the plan is unreadable, so the credits past the limit are not dropped

#### Scenario: Too many elements

- **WHEN** an NFO exceeds the element limit after its title
- **THEN** the plan is unreadable, so earlier relations are not replaced by a prefix
