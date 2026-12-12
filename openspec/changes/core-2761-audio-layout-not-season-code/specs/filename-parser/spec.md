## ADDED Requirements

### Requirement: Audio layouts are no season code

The parser SHALL NOT read an `NxM` token as a season/episode code when it is the tail of an audio
channel layout count: an audio codec word (with HD, MA, ES or X suffixes) followed by the layout
`N.NxM`, optionally after earlier `N.NxM +` layouts. A match with no such codec word SHALL still be a
season code.

#### Scenario: Layout counts

- **WHEN** the file is `Escaflowne (2000) (BDRip x265 AC3 5.1x2+2.0x3).mkv`, the same with
  `AC3 5.1x2 + 2.0x3`, or `... DTS-HD MA 5.1x2).mkv`
- **THEN** the class is `movie`, the title `Escaflowne` and the year 2000

#### Scenario: Season codes after a numeral

- **WHEN** the file is `Babylon.5.1x02.Soul.Hunter.mkv` or `Doctor.Who.2005.8x11+Extras.mkv`
- **THEN** the class is `episode`
