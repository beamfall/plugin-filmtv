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

#### Scenario: An absolute episode with an air date

- **WHEN** `Show - 063.mkv` has an NFO that gives its air date
- **THEN** it is still named by its absolute number, not as a season episode or
  a dated one

### Requirement: A dated file keeps its own date

The parser SHALL report the date an episode's file name carries (`file-date`)
apart from its air date, which an NFO can replace. `tv-dated` SHALL name only
files that carry a date, by that date, and no numbered preset SHALL name one.

#### Scenario: The NFO disagrees

- **WHEN** `Daily 2024-03-18.mkv` has an NFO aired on 2024-03-17
- **THEN** the new name carries `2024-03-18`

### Requirement: A show keeps the year its files carry

The parser SHALL report the year beside the show's name in the path
(`file-show-year`), and every TV preset SHALL write it after the show's name, in
the folder and the file. A year known only from metadata SHALL NOT be added.

#### Scenario: Two shows of one title

- **WHEN** a Library holds `BG (1978)` and `BG (2003)`
- **THEN** each keeps its own show folder

#### Scenario: A library without years

- **WHEN** files are already named without a year and metadata knows the year
- **THEN** no rename is proposed
