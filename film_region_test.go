package filmtv_test

import (
	"testing"

	sdk "github.com/beamfall/plugin-sdk"
	"github.com/beamfall/plugin-sdk/sdktest"

	filmtv "github.com/beamfall/plugin-filmtv"
)

// TestFilmCountryQualifierAutoApplies pins CORE-2920: a bracketed country
// qualifier in a film's folder or file name ("Title (US) (2014)") is not part
// of the title the catalog entry 'Title' is scored against, while a qualifier
// that is no country, or one with no matching entry, never auto-applies the
// wrong film.
func TestFilmCountryQualifierAutoApplies(t *testing.T) {
	parser := filmtv.New()
	parsed, ok := parser.Parse("/movies/Title (US) (2014)/Title (US) (2014).mkv", sdk.ParseProbe{})
	if !ok || parsed.Title != "Title" || parsed.Year != 2014 || parsed.Class != "movie" {
		t.Fatalf("parse = %+v, %v; want movie Title 2014", parsed, ok)
	}
	if kept, _ := parser.Parse("/movies/Crash (I) (2004).mkv", sdk.ParseProbe{}); kept.Title != "Crash (I)" {
		t.Fatalf("non-country bracket parsed as %q, want it kept", kept.Title)
	}

	scorer := filmtv.NewScorer()
	for _, c := range []sdktest.MatchCase{
		{Name: "folder-and-file", Path: "movies/Title (US) (2014)/Title (US) (2014).mkv",
			Candidates: []sdk.Candidate{{ID: "title", Title: "Title", Year: 2014}}, WantID: "title"},
		{Name: "folder-only", Path: "movies/Title (US) (2014)/video.mkv",
			Candidates: []sdk.Candidate{{ID: "title", Title: "Title", Year: 2014}}, WantID: "title"},
		{Name: "other-year-is-no-match", Path: "movies/Title (US) (2014)/Title (US) (2014).mkv",
			Candidates: []sdk.Candidate{{ID: "title", Title: "Title", Year: 1999}}, WantID: ""},
		{Name: "other-title-is-no-match", Path: "movies/Title (US) (2014)/Title (US) (2014).mkv",
			Candidates: []sdk.Candidate{{ID: "other", Title: "Titles of Nobility", Year: 2014}}, WantID: ""},
	} {
		c.MinScore = filmtv.AutoApplyThreshold
		if got := resolveCorpusMatch(t, parser, scorer, c); got != c.WantID {
			t.Errorf("%s: auto-applied %q, want %q", c.Name, got, c.WantID)
		}
	}
}
