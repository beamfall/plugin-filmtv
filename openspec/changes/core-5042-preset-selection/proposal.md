# Name films and episodes by their own patterns (CORE-5042)

## Why

A Library has one naming preset. The mixed default wrote an episode's stored
title and its code (`S02E03 · Name - S02E03.mkv`), a film preset named episodes
as films, and a numbered preset turned absolute episode 012 into `S01E12`.

## What Changes

- Film presets apply to films, TV presets to episodes (`class`).
- `mixed-standard` names films as `movie-folder` does and takes `tv-clean` and
  `tv-dated` as alternatives.
- A new `tv-absolute` preset keeps absolute numbering; `tv-clean` and
  `tv-detailed` take it as an alternative.
- The `sequence` Media field Core already stores is declared so a preset can
  require it to be absent.
- `file-date` and `file-show-year` record what the file's own path says, so TV
  names keep a dated file's date and a show's year whatever metadata reports.
- A file no preset fits keeps its name.

## Impact

Requires plugin-sdk `v0.7.15` (`Alternatives`, `AppliesWhen`). A host that does
not select presets would name episodes with the film pattern, so Core takes this
release together with its selection change. The two new fields fill on the first
scan after the upgrade; until then a dated episode is skipped and a show year is
not written.
