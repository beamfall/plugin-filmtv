package filmtv

import (
	"testing"

	sdk "github.com/beamfall/plugin-sdk"
)

// TestAnimeSeasonSuffixReadsSeason pins a season or cour marker ending a dashed
// anime series name (CORE-2719): the marker is the season, not title text, and
// the number is relative to it.
func TestAnimeSeasonSuffixReadsSeason(t *testing.T) {
	cases := []struct {
		path string
		want sdk.ParsedMedia
	}{
		{"[Erai-raws] Kingdom 3rd Season - 02 [1080p].mkv", sdk.ParsedMedia{Title: "Kingdom", Class: "episode", Sequence: "3", Index: 2}},
		{"[Group] Show 2nd Season - 05 [1080p].mkv", sdk.ParsedMedia{Title: "Show", Class: "episode", Sequence: "2", Index: 5}},
		{"[Group] Show Season 2 - 05 [1080p].mkv", sdk.ParsedMedia{Title: "Show", Class: "episode", Sequence: "2", Index: 5}},
		{"[Group] Show S2 - 05 [1080p].mkv", sdk.ParsedMedia{Title: "Show", Class: "episode", Sequence: "2", Index: 5}},
		{"[Group] Show Part 2 - 05 [1080p].mkv", sdk.ParsedMedia{Title: "Show", Class: "episode", Sequence: "2", Index: 5}},
		// No marker: the dashed number stays absolute.
		{"[Group] Show - 05 [1080p].mkv", sdk.ParsedMedia{Title: "Show", Class: "episode", Index: 5, AbsoluteOrdinal: 5}},
	}
	for _, c := range cases {
		got, ok := New().Parse(c.path, sdk.ParseProbe{})
		if !ok || got.Title != c.want.Title || got.Class != c.want.Class || got.Sequence != c.want.Sequence ||
			got.Index != c.want.Index || got.AbsoluteOrdinal != c.want.AbsoluteOrdinal {
			t.Errorf("%s: got %+v ok=%v, want %+v", c.path, got, ok, c.want)
		}
	}
	if got, _ := New().Parse("/movies/Season 2 (2019).mkv", sdk.ParseProbe{}); got.Class == "episode" {
		t.Errorf("a film titled with Season parsed as an episode: %+v", got)
	}
}

// TestAbsoluteRangeReadsBothNumbers pins a dashed absolute range (CORE-2718):
// both forms are episodes 1 to 2, while a numeric-looking title stays a title.
func TestAbsoluteRangeReadsBothNumbers(t *testing.T) {
	cases := []struct {
		path string
		want sdk.ParsedMedia
	}{
		{"/tv/Show - 01 - 02.mkv", sdk.ParsedMedia{Title: "Show", Class: "episode", Index: 1, IndexEnd: 2, AbsoluteOrdinal: 1}},
		{"/tv/Show - 01-02.mkv", sdk.ParsedMedia{Title: "Show", Class: "episode", Index: 1, IndexEnd: 2, AbsoluteOrdinal: 1}},
		{"/tv/Show - 12 - Class of 1999.mkv", sdk.ParsedMedia{Title: "Show", Class: "episode", Index: 12, AbsoluteOrdinal: 12}},
		{"/tv/Show - 107 - Strange Bedfellows.mkv", sdk.ParsedMedia{Title: "Show", Class: "episode", Index: 107, AbsoluteOrdinal: 107}},
	}
	for _, c := range cases {
		got, ok := New().Parse(c.path, sdk.ParseProbe{})
		if !ok || got.Title != c.want.Title || got.Class != c.want.Class || got.Index != c.want.Index ||
			got.IndexEnd != c.want.IndexEnd || got.AbsoluteOrdinal != c.want.AbsoluteOrdinal {
			t.Errorf("%s: got %+v ok=%v, want %+v", c.path, got, ok, c.want)
		}
	}
}
