package filmtv_test

import (
	"os"
	"testing"

	sdk "github.com/beamfall/plugin-sdk"
	"github.com/beamfall/plugin-sdk/sdktest"

	filmtv "github.com/beamfall/plugin-filmtv"
)

// absoluteOrderScorer is the scorer loaded with the absolute order of the
// TVmaze fixture show (Pioneer One: 12 regular episodes in season 1, then
// season 2, a special in between), so absolute 13 is S02E01.
func absoluteOrderScorer(t *testing.T) *filmtv.Scorer {
	t.Helper()
	data, err := os.ReadFile("testdata/tvmaze-show-episodes.json")
	if err != nil {
		t.Fatal(err)
	}
	episodes, err := filmtv.DecodeTVmazeEpisodes(data)
	if err != nil {
		t.Fatal(err)
	}
	return filmtv.NewScorer().WithAbsoluteOrder(episodes)
}

// absoluteOrderFamily is an absolute-numbered file against a frozen set of
// episode-level candidates: with the show's absolute order the scorer places
// the number on its season and episode (CORE-0362).
func absoluteOrderFamily() sdktest.MatchFamily {
	candidates := []sdk.Candidate{
		{ID: "s01e12", Title: "Pioneer One", Sequence: 1, Index: 12},
		{ID: "s02e01", Title: "Pioneer One", Sequence: 2, Index: 1},
		{ID: "s01e13", Title: "Pioneer One", Sequence: 1, Index: 13},
	}
	return sdktest.MatchFamily{
		Name: "anime-absolute-order",
		Cases: []sdktest.MatchCase{
			{Name: "absolute-13-is-s02e01", Path: "[Group] Pioneer One - 13 [1080p].mkv", Candidates: candidates, WantID: "s02e01"},
			{Name: "absolute-12-is-s01e12", Path: "[Group] Pioneer One - 12 [1080p].mkv", Candidates: candidates, WantID: "s01e12"},
			// Past the last regular episode the order cannot place it: the
			// number is left as parsed and the candidates tie.
			{Name: "absolute-past-order-is-unmatched", Path: "[Group] Pioneer One - 30 [1080p].mkv", Candidates: candidates, WantID: ""},
			// A season-and-episode file is not renumbered.
			{Name: "sxxeyy-unchanged", Path: "Pioneer.One.S01E12.mkv", Candidates: candidates, WantID: "s01e12"},
		},
	}
}

// TestMatchCorpusAbsoluteOrder runs the absolute-order family through the
// corpus harness, and again at AutoApplyThreshold, where a wrong pick is a
// false auto-apply.
func TestMatchCorpusAbsoluteOrder(t *testing.T) {
	scorer := absoluteOrderScorer(t)
	family := absoluteOrderFamily()
	sdktest.RunMatchCorpus(t, filmtv.New(), scorer, []sdktest.MatchFamily{family})
	parser := filmtv.New()
	for _, c := range family.Cases {
		c.MinScore = filmtv.AutoApplyThreshold
		if got := resolveCorpusMatch(t, parser, scorer, c); got != c.WantID {
			t.Errorf("%s: %q auto-applied %q, want %q", c.Name, c.Path, got, c.WantID)
		}
	}
}
