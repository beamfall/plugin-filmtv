# DISC-FILMTV-RATINGS-COLLECTIONS-1 (CORE-0363)

Partial receipt: ratings, collections, trailers and request spacing are in; language/region
settings and the OMDb secondary scraper are not.

## Already on main

- `bundle.go` maps TMDB `vote_average` and `vote_count`, release-date certification, `videos`
  trailers and `belongs_to_collection` into `film-series` entities on the movie scraper, with
  recorded fixtures in `testdata/tmdb-movie-*.json` and tests in `film_series_test.go`.

## This change

- `tmdb-movie` and `tmdb-tv` declare `MinRequestIntervalMS` of 500 ms each, so the pair stays
  inside TMDB's published ~40 requests per 10 s per address. `tvdb-series` declares 500 ms.
- `TestTMDBAndTVDBDeclareRequestSpacing` (`providers_test.go`) fails if any of the three loses
  its spacing or the TMDB pair exceeds 40 requests per 10 s.
- Check run: `GOWORK=off go test .` passed.

## Not done

- Metadata language, region and `include_adult` settings threaded through search, lookup and
  episode templates, with a `de-DE` recorded fixture. The templates are constants today and the
  settings and fixture need a recorded German TMDB response.
- OMDb as an optional keyed secondary scraper (IMDb, Rotten Tomatoes, Metacritic ratings), absent
  from the active set until a key is set (ADR-0162 section 3).
