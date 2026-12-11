package filmtv_test

import (
	"math"
	"os"
	"path/filepath"
	"sort"
	"testing"

	sdk "github.com/beamfall/plugin-sdk"
	"github.com/beamfall/plugin-sdk/sdktest"

	filmtv "github.com/beamfall/plugin-filmtv"
)

// TestMatchCorpus seeds the Film & TV plugin's matching-regression corpus via
// the SDK's sdktest.RunMatchCorpus harness: one MatchFamily per hostile-input
// class this plugin must not silently mis-resolve. Matching is fail-closed, so
// the regression a family guards is a *wrong match* — a WantID=="" case routing to the unmatched queue is the intended,
// passing outcome, not a failure.
func TestMatchCorpus(t *testing.T) {
	sdktest.RunMatchCorpus(t, filmtv.New(), filmtv.NewScorer(), corpusFamilies(t))
}

// corpusFamilies is the plugin's full matching-regression corpus,
// shared by the per-case harness (TestMatchCorpus) and the corpus-wide precision
// gate (TestMatchCorpusPrecision) so both grade against exactly the same fixtures.
func corpusFamilies(t *testing.T) []sdktest.MatchFamily {
	return []sdktest.MatchFamily{
		providerIDHintFamily(t),
		sceneNamingFamily(),
		multiEpisodeFamily(),
		splitMovieFamily(),
		animeAbsoluteNumberingFamily(),
		specialsFamily(),
		airDateFamily(),
		nonLatinTitleFamily(),
		yearDisambiguationFamily(),
		falseFriendTitleFamily(),
		popularityTieBreakFamily(),
		towerShowTitleFamily(),
	}
}

// MatchPrecisionTarget is the hard precision floor the whole corpus must clear:
// of every case where the fail-closed pipeline commits to a candidate (emits a
// non-empty match), at least this fraction must be the *correct* candidate.
// Precision here is the wrong-match regression expressed as an
// aggregate rate rather than a per-case assertion — a false positive is either a
// wrong ID on a should-match file or any match at all on a should-be-unmatched
// file (WantID==""). The corpus is verified to resolve every positive correctly
// (precision 1.0); the target sits just below that so a *single* new mis-resolve
// among the 22 positive cases (which would drop precision to ~0.955) reds this
// test. It is deliberately not 1.0, so the metric — not an incidental exact
// count — is what the gate asserts.
const MatchPrecisionTarget = 0.96

// TestMatchCorpusPrecision states a corpus-wide precision target and fails below
// it. It reuses the same fixtures TestMatchCorpus grades per case,
// but instead of asserting each case in isolation it measures aggregate match
// precision — correct positive matches over all positive matches emitted — and
// requires it to clear MatchPrecisionTarget. This guards against a scoring change
// that trades a broad accuracy regression for still passing every individual
// pinned case: the rate catches drift the per-case corpus could miss as it grows.
func TestMatchCorpusPrecision(t *testing.T) {
	parser, scorer := filmtv.New(), filmtv.NewScorer()
	truePositives, positives := 0, 0
	for _, fam := range corpusFamilies(t) {
		for _, c := range fam.Cases {
			gotID := resolveCorpusMatch(t, parser, scorer, c)
			if gotID == "" {
				continue // fail-closed to unmatched — not a positive match
			}
			positives++
			if gotID == c.WantID {
				truePositives++
			}
		}
	}
	if positives == 0 {
		t.Fatal("corpus emitted no positive matches; precision is undefined — check the fixtures")
	}
	precision := float64(truePositives) / float64(positives)
	if precision < MatchPrecisionTarget {
		t.Errorf("corpus match precision %.4f (%d/%d correct) is below the %.4f target",
			precision, truePositives, positives, MatchPrecisionTarget)
	}
}

func providerIDHintFamily(t *testing.T) sdktest.MatchFamily {
	t.Helper()
	root := t.TempDir()
	nfoDir := filepath.Join(root, "The Matrix (1999) {tmdb-999}")
	nfoMedia := filepath.Join(nfoDir, "The.Matrix.1999.mkv")
	writeCorpusFile(t, nfoMedia, "")
	writeCorpusFile(t, filepath.Join(nfoDir, "movie.nfo"), `<movie><uniqueid type="imdb">tt0133093</uniqueid></movie>`)
	urlDir := filepath.Join(root, "URL only")
	urlMedia := filepath.Join(urlDir, "The.Matrix.1999.mkv")
	writeCorpusFile(t, urlMedia, "")
	writeCorpusFile(t, filepath.Join(urlDir, "movie.nfo"), "https://www.themoviedb.org/movie/603")

	return sdktest.MatchFamily{
		Name: "provider-id-hints",
		Cases: []sdktest.MatchCase{
			{Name: "tmdb-folder-tag-zero-search", Path: "The Matrix (1999) {tmdb-603}/The.Matrix.1999.mkv", Candidates: []sdk.Candidate{{ID: "603", Title: "The Matrix"}}, WantID: "603", HintProvider: "tmdb"},
			{Name: "nfo-beats-conflicting-folder-tag", Path: nfoMedia, Candidates: []sdk.Candidate{{ID: "tt0133093", Title: "The Matrix"}, {ID: "999", Title: "The Matrix"}}, WantID: "tt0133093", HintProvider: "imdb"},
			{Name: "url-only-nfo-zero-search", Path: urlMedia, Candidates: []sdk.Candidate{{ID: "603", Title: "The Matrix"}}, WantID: "603", HintProvider: "tmdb"},
		},
	}
}

func writeCorpusFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// corpusAmbiguityMargin mirrors sdktest's unexported ambiguityMargin: the band
// below the top score inside which a second candidate makes the pick ambiguous.
const corpusAmbiguityMargin = 0.05

// resolveCorpusMatch runs the same parse → score → fail-closed pick the SDK's
// RunMatchCorpus grades against, returning the resolved candidate ID or "" for
// unmatched: the single candidate strictly above the floor wins; nothing above
// the floor, an ambiguous top band (a second candidate within
// corpusAmbiguityMargin of the best), or an exact-score tie without a unique
// popularity winner all route to unmatched. Popularity only breaks true
// equal-score ties at the top — it never promotes a lower score. Kept in
// lockstep with sdktest.pickMatch's documented rule.
func resolveCorpusMatch(t *testing.T, p sdk.FilenameParser, s sdk.MatchScorer, c sdktest.MatchCase) string {
	t.Helper()
	parsed, ok := p.Parse(c.Path, c.Probe)
	if !ok {
		return ""
	}
	if err := sdk.ValidateParseHints(parsed); err != nil {
		t.Fatalf("case %q: parser hint contract: %v", c.Name, err)
	}
	providers := make([]string, 0, len(parsed.ProviderIDs))
	for provider := range parsed.ProviderIDs {
		providers = append(providers, provider)
	}
	sort.Strings(providers)
	for _, provider := range providers {
		for _, candidate := range c.Candidates {
			if candidate.ID == parsed.ProviderIDs[provider] {
				return candidate.ID
			}
		}
	}
	floor := c.MinScore
	if floor == 0 {
		floor = sdktest.DefaultMatchThreshold
	}
	type scoredCandidate struct {
		candidate sdk.Candidate
		score     float64
	}
	var scored []scoredCandidate
	best := scoredCandidate{score: floor}
	for _, cand := range c.Candidates {
		score := s.Score(cand, parsed)
		if math.IsNaN(score) || score < 0 || score > 1 {
			t.Fatalf("case %q: scorer returned %v for candidate %q, out of contract range [0,1]", c.Name, score, cand.ID)
		}
		entry := scoredCandidate{candidate: cand, score: score}
		scored = append(scored, entry)
		if score > best.score {
			best = entry
		}
	}
	if best.candidate.ID == "" {
		return ""
	}
	var band []scoredCandidate
	for _, entry := range scored {
		if best.score-entry.score < corpusAmbiguityMargin {
			band = append(band, entry)
		}
	}
	if len(band) < 2 {
		return best.candidate.ID
	}
	var exactTop []scoredCandidate
	for _, entry := range band {
		if entry.score == best.score {
			exactTop = append(exactTop, entry)
		}
	}
	if len(exactTop) < 2 {
		return ""
	}
	popular := exactTop[0]
	popularityTied := false
	popularityEligible := popular.candidate.Popularity > 0
	for _, entry := range exactTop[1:] {
		eligible := entry.candidate.Popularity > 0
		switch {
		case eligible && (!popularityEligible || entry.candidate.Popularity > popular.candidate.Popularity):
			popular, popularityTied, popularityEligible = entry, false, true
		case eligible && popularityEligible && entry.candidate.Popularity == popular.candidate.Popularity:
			popularityTied = true
		}
	}
	if !popularityEligible || popularityTied {
		return ""
	}
	return popular.candidate.ID
}

// sceneNamingFamily covers scene-release episode tokens (XxYY shorthand,
// SxxEyy) resolving against the right series and not a same-vocabulary sibling.
func sceneNamingFamily() sdktest.MatchFamily {
	candidates := []sdk.Candidate{
		{ID: "some-show", Title: "Some Show"},
		{ID: "another-series", Title: "Another Series"},
	}
	return sdktest.MatchFamily{
		Name: "scene-naming",
		Cases: []sdktest.MatchCase{
			{Name: "xxyy-shorthand", Path: "Some.Show.2x05.Great.Episode.mkv", Candidates: candidates, WantID: "some-show"},
			{Name: "no-candidate-clears-floor", Path: "Some.Show.2x05.Great.Episode.mkv",
				Candidates: []sdk.Candidate{{ID: "unrelated", Title: "Totally Unrelated Title"}}, WantID: ""},
			// A show-level candidate makes no claim about the episode: it
			// scores 0.01 below an agreeing one, inside the corpus's 0.05
			// ambiguity margin, so the corpus reads the pair as a tie. Core
			// ranks the agreeing candidate first (TestSeasonEpisodeAgreement).
			{Name: "show-level-and-agreeing-episode-candidates-tie", Path: "Some.Show.S02E05.mkv",
				Candidates: []sdk.Candidate{
					{ID: "series-level", Title: "Some Show"},
					{ID: "episode-level", Title: "Some Show", Sequence: 2, Index: 5},
				}, WantID: ""},
			{Name: "wrong-episode-candidate-loses-to-show-level", Path: "Some.Show.S02E05.mkv",
				Candidates: []sdk.Candidate{
					{ID: "series-level", Title: "Some Show"},
					{ID: "episode-level", Title: "Some Show", Sequence: 2, Index: 6},
				}, WantID: "series-level"},
		},
	}
}

// multiEpisodeFamily covers SxxEyy-Ezz multi-episode range files resolving to
// the right series from the episode-range parse alone.
func multiEpisodeFamily() sdktest.MatchFamily {
	candidates := []sdk.Candidate{
		{ID: "show-name", Title: "Show Name"},
		{ID: "different-series", Title: "Different Series"},
	}
	return sdktest.MatchFamily{
		Name: "multi-episode",
		Cases: []sdktest.MatchCase{
			{Name: "three-episode-range", Path: "Show.Name.S01E01-E02-E03.mkv", Candidates: candidates, WantID: "show-name"},
			{Name: "unparseable-noise-only", Path: "1080p.x264.mkv", Candidates: candidates, WantID: ""},
			// Episode-level candidates: each episode the range covers agrees
			// with the file and one outside it does not (CORE-0362).
			{Name: "range-covers-last-episode", Path: "Show.Name.S01E03E04.mkv",
				Candidates: []sdk.Candidate{
					{ID: "s01e04", Title: "Show Name", Sequence: 1, Index: 4},
					{ID: "s01e05", Title: "Show Name", Sequence: 1, Index: 5},
				},
				WantID: "s01e04"},
			{Name: "range-covers-first-episode", Path: "Show.Name.S01E03-E04.mkv",
				Candidates: []sdk.Candidate{
					{ID: "s01e03", Title: "Show Name", Sequence: 1, Index: 3},
					{ID: "s01e02", Title: "Show Name", Sequence: 1, Index: 2},
				},
				WantID: "s01e03"},
		},
	}
}

// splitMovieFamily covers a movie released as Part1/Part2 files with no film
// folder and no year: a "Part" marker stacks only with a year or a matching
// film folder (the editions-and-parts auto-apply family covers that), so here
// the parser carries "Part" into the title and the fixture pins that
// containment scoring still resolves both parts, for review, to the same
// candidate and not an unrelated title.
func splitMovieFamily() sdktest.MatchFamily {
	candidates := []sdk.Candidate{
		{ID: "grand-adventure", Title: "The Grand Adventure"},
		{ID: "unrelated", Title: "City Lights"},
	}
	return sdktest.MatchFamily{
		Name: "split-movie",
		Cases: []sdktest.MatchCase{
			{Name: "part-1", Path: "The.Grand.Adventure.Part1.mkv", Candidates: candidates, WantID: "grand-adventure"},
			{Name: "part-2", Path: "The.Grand.Adventure.Part.2.mkv", Candidates: candidates, WantID: "grand-adventure"},
		},
	}
}

// animeAbsoluteNumberingFamily covers bare-number episode filenames (no SxxEyy
// token at all — the parser resolves them as a plain title match). A clean
// series name resolves; a title-only match that's equally contained in two
// franchise-sibling candidates (e.g. "Naruto" vs "Naruto Shippuden") is a
// genuine ambiguity and must fail closed to unmatched, not guess.
func animeAbsoluteNumberingFamily() sdktest.MatchFamily {
	return sdktest.MatchFamily{
		Name: "anime-absolute-numbering",
		Cases: []sdktest.MatchCase{
			{
				Name: "absolute-number-clean-match",
				Path: "Naruto - 001 [1080p].mkv",
				Candidates: []sdk.Candidate{
					{ID: "naruto", Title: "Naruto"},
					{ID: "bleach", Title: "Bleach"},
				},
				WantID: "naruto",
			},
			{
				Name: "franchise-sibling-tie-is-unmatched",
				Path: "Naruto.Shippuden.052.mkv",
				Candidates: []sdk.Candidate{
					{ID: "naruto-shippuden", Title: "Naruto Shippuden"},
					{ID: "naruto", Title: "Naruto"},
				},
				WantID: "",
			},
		},
	}
}

// specialsFamily covers season 0: an S00Exx file matches the special it
// names in a provider's season 0, not the regular episode with the same
// number and not another special (CORE-0362). The specials carry
// SequencePresent, as a provider listing season 0 does.
func specialsFamily() sdktest.MatchFamily {
	candidates := []sdk.Candidate{
		{ID: "s00e01", Title: "Show Name", Sequence: 0, SequencePresent: true, Index: 1},
		{ID: "s00e02", Title: "Show Name", Sequence: 0, SequencePresent: true, Index: 2},
		{ID: "s01e01", Title: "Show Name", Sequence: 1, Index: 1},
	}
	return sdktest.MatchFamily{
		Name: "specials",
		Cases: []sdktest.MatchCase{
			{Name: "s00e01-matches-first-special", Path: "Show.Name.S00E01.mkv", Candidates: candidates, WantID: "s00e01"},
			{Name: "s00e02-in-specials-folder", Path: "Show Name/Specials/Show Name - S00E02.mkv", Candidates: candidates, WantID: "s00e02"},
			{Name: "s01e01-is-not-a-special", Path: "Show.Name.S01E01.mkv", Candidates: candidates, WantID: "s01e01"},
		},
	}
}

// airDateFamily covers dated (daily) episodes: the air date is the episode
// key and the series title before it still resolves the show, in either
// separator (CORE-0362).
func airDateFamily() sdktest.MatchFamily {
	candidates := []sdk.Candidate{
		{ID: "the-daily-show", Title: "The Daily Show"},
		{ID: "the-late-show", Title: "The Late Show"},
	}
	return sdktest.MatchFamily{
		Name: "air-date",
		Cases: []sdktest.MatchCase{
			{Name: "dashed-date", Path: "The Daily Show 2024-03-05.mkv", Candidates: candidates, WantID: "the-daily-show"},
			{Name: "dotted-date-with-guest", Path: "The.Daily.Show.2024.01.15.Guest.1080p.WEB.mkv", Candidates: candidates, WantID: "the-daily-show"},
			{Name: "unrelated-show-unmatched", Path: "Some Other Show 2024-03-05.mkv", Candidates: candidates, WantID: ""},
		},
	}
}

// nonLatinTitleFamily covers CJK and Hangul titles: title normalization is
// Unicode-letter-aware, so exact and near-exact non-Latin titles resolve like
// any other script, and an unrelated non-Latin candidate does not.
func nonLatinTitleFamily() sdktest.MatchFamily {
	return sdktest.MatchFamily{
		Name: "non-latin-titles",
		Cases: []sdktest.MatchCase{
			{
				Name: "japanese-title-no-year",
				Path: "進撃の巨人.01.mkv",
				Candidates: []sdk.Candidate{
					{ID: "aot", Title: "進撃の巨人"},
					{ID: "other", Title: "鬼滅の刃"},
				},
				WantID: "aot",
			},
			{
				Name: "korean-title-with-year",
				Path: "기생충.2019.1080p.BluRay.mkv",
				Candidates: []sdk.Candidate{
					{ID: "parasite", Title: "기생충", Year: 2019},
					{ID: "other", Title: "설국열차", Year: 2013},
				},
				WantID: "parasite",
			},
		},
	}
}

// yearDisambiguationFamily is the corpus's hard "same title, different year"
// class: remakes and franchise entries that share an identical
// title, where the parsed year is the only signal separating them. It exercises
// the scorer's year-corroboration weight (score.go yearScore) as the deciding
// factor, and — critically — pins the fail-closed outcome when the filename
// carries no year at all: two identically-titled candidates then both score a
// perfect title-only 1.0, tie, and must route to unmatched rather than let the
// pipeline silently pick the first (a wrong-match regression; the fail-closed
// baseline routes ties to the unmatched queue).
func yearDisambiguationFamily() sdktest.MatchFamily {
	duneRemakes := []sdk.Candidate{
		{ID: "dune-1984", Title: "Dune", Year: 1984},
		{ID: "dune-2021", Title: "Dune", Year: 2021},
	}
	return sdktest.MatchFamily{
		Name: "year-disambiguation",
		Cases: []sdktest.MatchCase{
			// Filename year picks the right remake: exact-year candidate scores a
			// perfect 1.0, the wrong-year twin only its title weight (0.7).
			{Name: "remake-year-picks-original", Path: "Dune.1984.1080p.BluRay.x264.mkv", Candidates: duneRemakes, WantID: "dune-1984"},
			{Name: "remake-year-picks-reboot", Path: "Dune.2021.2160p.mkv", Candidates: duneRemakes, WantID: "dune-2021"},
			// No year token at all: both same-title candidates tie at title-only
			// 1.0, so the pick is a genuine ambiguity and must fail closed.
			{Name: "no-year-same-title-tie-is-unmatched", Path: "Dune.1080p.BluRay.mkv", Candidates: duneRemakes, WantID: ""},
			// Release-vs-air-year drift (±1): a one-year-off candidate still clears
			// on the half-weight year match and beats a far-off same-title sibling.
			{Name: "air-year-drift-still-resolves", Path: "The.Show.2011.1080p.mkv",
				Candidates: []sdk.Candidate{
					{ID: "the-show-2010", Title: "The Show", Year: 2010},
					{ID: "the-show-1999", Title: "The Show", Year: 1999},
				}, WantID: "the-show-2010"},
		},
	}
}

// falseFriendTitleFamily is the corpus's substring/containment "false friend"
// class: candidates whose titles overlap by containment or shared
// tokens but are not the same work. It pins that an exact match wins over a
// merely-contained franchise sibling (a sequel title must not steal the base
// film), and that a containment false friend ("Office Space" vs "The Office")
// stays below the fail-closed floor rather than being accepted on the 0.85
// containment bump alone.
func falseFriendTitleFamily() sdktest.MatchFamily {
	return sdktest.MatchFamily{
		Name: "false-friend-titles",
		Cases: []sdktest.MatchCase{
			// Exact title (1.0) beats the contained sequel title (0.85 containment,
			// discounted further by the conflicting year) — the sequel must not
			// capture a file that names only the base title.
			{Name: "sequel-does-not-steal-base-title", Path: "Toy.Story.1995.mkv",
				Candidates: []sdk.Candidate{
					{ID: "toy-story", Title: "Toy Story", Year: 1995},
					{ID: "toy-story-3", Title: "Toy Story 3", Year: 2010},
				}, WantID: "toy-story"},
			// The parsed title carries the sequel tokens ("Dune Part Two"): the
			// exact sequel candidate wins over the contained base-title film.
			{Name: "sequel-title-resolves-to-sequel", Path: "Dune.Part.Two.2024.2160p.mkv",
				Candidates: []sdk.Candidate{
					{ID: "dune-part-two", Title: "Dune Part Two", Year: 2024},
					{ID: "dune-2021", Title: "Dune", Year: 2021},
				}, WantID: "dune-part-two"},
			// Containment false friend: "The Office" is contained in nothing here,
			// and its token overlap with "Office Space" lands well below the floor,
			// so the exact "Office Space" is the only candidate that clears.
			{Name: "containing-title-false-friend-below-floor", Path: "Office.Space.1999.mkv",
				Candidates: []sdk.Candidate{
					{ID: "office-space", Title: "Office Space", Year: 1999},
					{ID: "the-office", Title: "The Office"},
				}, WantID: "office-space"},
		},
	}
}

// popularityTieBreakFamily pins the harness's exact-tie-only popularity
// semantics (sdktest.pickMatch): two candidates with identical title AND year
// score an exact tie, and a unique Candidate.Popularity winner breaks it — but
// equal popularity leaves a genuine tie that must fail closed to unmatched.
// The scorer itself never reads Popularity (TestPopularityDoesNotChangeScore);
// this family exercises the ranking layer the corpus grades against.
func popularityTieBreakFamily() sdktest.MatchFamily {
	return sdktest.MatchFamily{
		Name: "popularity-tiebreak",
		Cases: []sdktest.MatchCase{
			// A duplicate catalog entry (same title, same year) is an exact
			// score tie; the unique popularity signal picks the canonical one.
			{Name: "exact-tie-unique-popularity-wins", Path: "Sintel.2010.1080p.mkv",
				Candidates: []sdk.Candidate{
					{ID: "sintel-dup", Title: "Sintel", Year: 2010, Popularity: 2},
					{ID: "sintel", Title: "Sintel", Year: 2010, Popularity: 80},
				}, WantID: "sintel"},
			// Equal popularity breaks nothing: the exact tie stays a genuine
			// ambiguity and routes to unmatched (popularity never guesses).
			{Name: "exact-tie-equal-popularity-is-unmatched", Path: "Sintel.2010.1080p.mkv",
				Candidates: []sdk.Candidate{
					{ID: "sintel-a", Title: "Sintel", Year: 2010, Popularity: 10},
					{ID: "sintel-b", Title: "Sintel", Year: 2010, Popularity: 10},
				}, WantID: ""},
		},
	}
}

// towerShowTitleFamily holds real library names from the CORE-2311 tower
// queue, each against TMDB's show-level candidates: no year, no ordinals on
// the candidate, and a title that differs by an apostrophe, "&" or a country
// qualifier. The corpus grades which candidate resolves; whether a one-sided
// country qualifier may auto-apply is pinned by TestTowerShowTitles (it may
// not without a year).
func towerShowTitleFamily() sdktest.MatchFamily {
	return sdktest.MatchFamily{
		Name: "tower-show-titles",
		Cases: []sdktest.MatchCase{
			{Name: "country-qualified-show", Path: "TV/The Traitors (UK)/Season 1/The.Traitors.UK.S01E01.mkv",
				Candidates: []sdk.Candidate{{ID: "traitors", Title: "The Traitors", Year: 2022}}, WantID: "traitors"},
			{Name: "dropped-apostrophe", Path: "TV/Its Always Sunny in Philadelphia/Season 1/Its.Always.Sunny.in.Philadelphia.S01E01.mkv",
				Candidates: []sdk.Candidate{{ID: "sunny", Title: "It's Always Sunny in Philadelphia", Year: 2005}}, WantID: "sunny"},
			{Name: "ampersand-spelled-and", Path: "TV/Key and Peele/Season 1/Key.and.Peele.S01E01.mkv",
				Candidates: []sdk.Candidate{{ID: "kp", Title: "Key & Peele", Year: 2012}}, WantID: "kp"},
			{Name: "country-matched-candidate-wins", Path: "TV/The Office (US)/Season 1/The.Office.US.S01E01.mkv",
				Candidates: []sdk.Candidate{{ID: "office-us", Title: "The Office (US)", Year: 2005}, {ID: "office", Title: "The Office", Year: 2001}}, WantID: "office-us"},
			// Two national versions under one title tie: fail closed.
			{Name: "same-title-national-versions-tie", Path: "TV/The Office (UK)/Season 1/The.Office.UK.S01E01.mkv",
				Candidates: []sdk.Candidate{{ID: "office-a", Title: "The Office", Year: 2001}, {ID: "office-b", Title: "The Office", Year: 2005}}, WantID: ""},
			{Name: "other-country-version-is-no-match", Path: "TV/The Office (UK)/Season 1/The.Office.UK.S01E01.mkv",
				Candidates: []sdk.Candidate{{ID: "office-us", Title: "The Office (US)", Year: 2005}}, WantID: ""},
			{Name: "unqualified-title-national-versions-tie", Path: "TV/Shameless/Season 1/Shameless.S01E01.mkv",
				Candidates: []sdk.Candidate{{ID: "shameless-us", Title: "Shameless (US)", Year: 2011}, {ID: "shameless-uk", Title: "Shameless (UK)", Year: 2004}}, WantID: ""},
		},
	}
}

// TestMatchCorpusAutoApply grades the auto-apply decision itself: every case
// resolves with its floor raised to filmtv.AutoApplyThreshold, so a match here
// is one core would apply without review. A wrong ID, or any pick on a
// WantID=="" case, is a false auto-apply, and the corpus allows none. The
// short-title families pin the substring regression: a title that is a few
// whole words of a longer one ("It" in "It Follows") must not auto-apply even
// with an agreeing year, while the folder, edition and stacked-part families
// show the folder context lifting real files over the bar.
func TestMatchCorpusAutoApply(t *testing.T) {
	parser, scorer := filmtv.New(), filmtv.NewScorer()
	falseApplies, applied, missed := 0, 0, 0
	for _, fam := range autoApplyFamilies() {
		for _, c := range fam.Cases {
			c.MinScore = filmtv.AutoApplyThreshold
			gotID := resolveCorpusMatch(t, parser, scorer, c)
			switch {
			case gotID == "" && c.WantID != "":
				missed++
				t.Errorf("%s/%s: %q did not auto-apply, want %q", fam.Name, c.Name, c.Path, c.WantID)
			case gotID != "" && gotID != c.WantID:
				falseApplies++
				t.Errorf("%s/%s: %q auto-applied %q, want %q", fam.Name, c.Name, c.Path, gotID, c.WantID)
			case gotID != "":
				applied++
			}
		}
	}
	t.Logf("auto-apply at %.2f: %d correct, %d false, %d missed", filmtv.AutoApplyThreshold, applied, falseApplies, missed)
	if applied == 0 {
		t.Fatal("no case auto-applied; the corpus no longer exercises the threshold")
	}
}

// autoApplyFamilies is the auto-apply threshold corpus: short titles inside
// longer ones (the false-auto-apply class), and the folder-context, edition and
// stacked-part names that must still clear the bar.
func autoApplyFamilies() []sdktest.MatchFamily {
	return []sdktest.MatchFamily{
		{
			Name: "short-title-substring",
			Cases: []sdktest.MatchCase{
				{Name: "it-vs-it-follows-same-year", Path: "It (2014).mkv",
					Candidates: []sdk.Candidate{{ID: "it-follows", Title: "It Follows", Year: 2014}}},
				{Name: "it-vs-it-follows-no-year", Path: "It.mkv",
					Candidates: []sdk.Candidate{{ID: "it-follows", Title: "It Follows", Year: 2014}}},
				{Name: "heat-vs-the-heat-same-year", Path: "Heat (2013).mkv",
					Candidates: []sdk.Candidate{{ID: "the-heat", Title: "The Heat", Year: 2013}}},
				{Name: "toy-story-vs-toy-story-3", Path: "Toy Story (2010).mkv",
					Candidates: []sdk.Candidate{{ID: "toy-story-3", Title: "Toy Story 3", Year: 2010}}},
				{Name: "star-wars-vs-force-awakens", Path: "Star Wars (2015).mkv",
					Candidates: []sdk.Candidate{{ID: "tfa", Title: "Star Wars: The Force Awakens", Year: 2015}}},
				{Name: "matrix-vs-revolutions-drift", Path: "Matrix (2002).mkv",
					Candidates: []sdk.Candidate{{ID: "revolutions", Title: "The Matrix Revolutions", Year: 2003}}},
				{Name: "alien-vs-aliens", Path: "Alien (1986).mkv",
					Candidates: []sdk.Candidate{{ID: "aliens", Title: "Aliens", Year: 1986}}},
				{Name: "longer-title-vs-short-candidate", Path: "It Follows (2017).mkv",
					Candidates: []sdk.Candidate{{ID: "it", Title: "It", Year: 2017}}},
				{Name: "near-complete-containment-applies", Path: "Lord of the Rings (2001).mkv",
					Candidates: []sdk.Candidate{{ID: "lotr", Title: "The Lord of the Rings", Year: 2001}},
					WantID:     "lotr"},
				{Name: "exact-short-title-applies", Path: "It (2017).mkv",
					Candidates: []sdk.Candidate{
						{ID: "it", Title: "It", Year: 2017},
						{ID: "it-follows", Title: "It Follows", Year: 2014},
					},
					WantID: "it"},
			},
		},
		{
			Name: "folder-context",
			Cases: []sdktest.MatchCase{
				{Name: "generic-file-in-film-folder", Path: "Movies/Inception (2010)/video.mkv",
					Candidates: []sdk.Candidate{{ID: "inception", Title: "Inception", Year: 2010}, {ID: "other", Title: "Interstellar", Year: 2014}},
					WantID:     "inception"},
				{Name: "folder-year-picks-remake", Path: "Movies/Dune (2021)/dune.mkv",
					Candidates: []sdk.Candidate{{ID: "dune-1984", Title: "Dune", Year: 1984}, {ID: "dune-2021", Title: "Dune", Year: 2021}},
					WantID:     "dune-2021"},
				{Name: "extra-does-not-take-film", Path: "Movies/Heat (1995)/Extras/Behind the Scenes.mkv",
					Candidates: []sdk.Candidate{{ID: "heat", Title: "Heat", Year: 1995}, {ID: "the-heat", Title: "The Heat", Year: 2013}}},
			},
		},
		specialsFamily(),
		airDateFamily(),
		{
			Name: "editions-and-parts",
			Cases: []sdktest.MatchCase{
				{Name: "edition-suffix", Path: "Movies/Movie (2010)/Movie (2010) - Director's Cut.mkv",
					Candidates: []sdk.Candidate{{ID: "movie", Title: "Movie", Year: 2010}, {ID: "movie-43", Title: "Movie 43", Year: 2013}},
					WantID:     "movie"},
				{Name: "edition-tag", Path: "Movies/Blade Runner (1982)/Blade Runner (1982) {edition-Final Cut}.mkv",
					Candidates: []sdk.Candidate{{ID: "br", Title: "Blade Runner", Year: 1982}, {ID: "br2049", Title: "Blade Runner 2049", Year: 2017}},
					WantID:     "br"},
				{Name: "stack-cd1", Path: "Movies/Heat (1995)/Heat (1995) cd1.mkv",
					Candidates: []sdk.Candidate{{ID: "heat", Title: "Heat", Year: 1995}, {ID: "the-heat", Title: "The Heat", Year: 2013}},
					WantID:     "heat"},
				{Name: "stack-cd2", Path: "Movies/Heat (1995)/Heat (1995) cd2.mkv",
					Candidates: []sdk.Candidate{{ID: "heat", Title: "Heat", Year: 1995}, {ID: "the-heat", Title: "The Heat", Year: 2013}},
					WantID:     "heat"},
				{Name: "stack-part-in-folder", Path: "Movies/The Grand Adventure (2010)/The.Grand.Adventure.Part1.mkv",
					Candidates: []sdk.Candidate{{ID: "grand-adventure", Title: "The Grand Adventure", Year: 2010}},
					WantID:     "grand-adventure"},
				{Name: "part-in-title-no-folder", Path: "Harry Potter and the Deathly Hallows Part 1 (2010).mkv",
					Candidates: []sdk.Candidate{{ID: "hp7-1", Title: "Harry Potter and the Deathly Hallows: Part 1", Year: 2010}, {ID: "hp7-2", Title: "Harry Potter and the Deathly Hallows: Part 2", Year: 2011}},
					WantID:     "hp7-1"},
			},
		},
	}
}
