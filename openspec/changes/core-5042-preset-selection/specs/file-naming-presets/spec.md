# file-naming-presets Specification

## ADDED Requirements

### Requirement: Films and episodes are named by their own patterns

A film preset SHALL apply only to films and a TV preset only to episodes. The
mixed default SHALL name films in title folders and episodes under their show
and season.

#### Scenario: A mixed Library

- **WHEN** a mixed Library holding a film and an episode is organized with the
  default preset
- **THEN** the film moves into its title folder and the episode under its show
  and season, and a rescan reads both back unchanged

#### Scenario: An episode with no season

- **WHEN** an episode has no season relation
- **THEN** no preset names it and it keeps its current name

### Requirement: Absolute numbering survives a rename

An episode numbered absolutely SHALL keep its absolute number.

#### Scenario: Episode 012

- **WHEN** `Show - 012.mkv` is organized
- **THEN** the new name carries `012`, not a season and episode code
