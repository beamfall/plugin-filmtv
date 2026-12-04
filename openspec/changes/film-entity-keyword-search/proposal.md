# Find Film and TV entities in catalog search

Related Core work: CORE-2525 and the catalog search ranking contract.

Film and TV imports people, studios, and genres into the catalog. These kinds
currently omit the full-text search opt-in, so their names can be absent from
global keyword results even when users can browse the records.

Opt the three kinds into Core's existing entity keyword search. Core retains
its library visibility and Reveal checks and uses the same ranked result list
for these kinds and other catalog items.
