## Why

An audio channel layout count such as `5.1x2` in `AC3 5.1x2+2.0x3` matched the `NxM` season code
pattern, so a film parsed as season 1, episode 2 (CORE-2761, found by the PTT corpus).

## What Changes

- The `NxM` season code is skipped when it is the tail of an audio layout: an audio codec word (with
  its HD/MA/ES suffixes) then the layout's leading `N.`, optionally after earlier `N.NxM +` layouts.
- No codec word, no skip: `Babylon.5.1x02`, `Stargate.SG-1.1x02` and `Doctor.Who.2005.8x11+Extras`
  stay season codes.
