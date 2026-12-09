# player-spec Specification

## Purpose

The Player Specs this plugin declares, which tell core and the clients how the player presents its Media (ADR-0246).

## Requirements

### Requirement: The bundle declares its Player Spec

This plugin SHALL declare a Player Spec (`video`) with `schemaVersion` 1 and an explicit `requiredCapabilities`: the `video` host preset: scrubbing, intro and credits markers and the next-episode card. The specs SHALL pass the plugin-sdk validator with no diagnostics.

#### Scenario: Play a film or an episode

- **WHEN** a client resolves the Player Spec for a film or an episode
- **THEN** the resolved spec is the `video` preset
