## ADDED Requirements

### Requirement: Film and TV names appear in catalog keyword search

The Film and TV bundle SHALL declare the person, studio, and genre entity
kinds full-text searchable. Search results SHALL remain subject to Core's
library visibility and Reveal rules.

#### Scenario: Search for a person, studio, or genre by name

- **WHEN** a Profile searches for the name of an imported person, studio, or genre
- **THEN** its entity is eligible for a ranked keyword result if its Library is visible to that Profile

#### Scenario: A matching entity is in a hidden Library

- **WHEN** a matching entity belongs to a Library hidden from the searching Profile
- **THEN** the search excludes the matching entity
