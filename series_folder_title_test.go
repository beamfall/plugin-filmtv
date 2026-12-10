package filmtv_test

import (
	"testing"

	sdk "github.com/beamfall/plugin-sdk"

	filmtv "github.com/beamfall/plugin-filmtv"
)

// TestEpisodeSeriesTitleFromShowFolder pins the owner's Unmatched records
// (CORE-4050): a scene-style episode name drops words, parentheses and the
// year that the show folder spells out. The folder is the series as the
// owner named it, so when the file's series is the folder's title with words
// left out, the folder's title, year and country qualifier win.
func TestEpisodeSeriesTitleFromShowFolder(t *testing.T) {
	parser := filmtv.New()
	cases := []struct {
		name, path string
		want       sdk.ParsedMedia
	}{
		{"parenthesised-word-dropped", "/mnt/user/tv/Dogs Behaving (Very) Badly/Dogs.Behaving.Badly.S07E13.1080p.WEB.h264-GRP.mkv",
			sdk.ParsedMedia{Title: "Dogs Behaving (Very) Badly", Class: "episode", Sequence: "7", Index: 13}},
		{"folder-year-in-season-folder", "/mnt/user/tv/Dogs Behaving (Very) Badly (2019)/Season 07/Dogs.Behaving.Badly.S07E13.mkv",
			sdk.ParsedMedia{Title: "Dogs Behaving (Very) Badly", Year: 2019, Class: "episode", Sequence: "7", Index: 13}},
		{"same-title-takes-folder-year", "/mnt/user/tv/The Office (2005)/Season 2/The.Office.S02E01.720p.mkv",
			sdk.ParsedMedia{Title: "The Office", Year: 2005, Class: "episode", Sequence: "2", Index: 1}},
		{"folder-region-qualifier", "/mnt/user/tv/The Office (US)/The.Office.S02E01.720p.mkv",
			sdk.ParsedMedia{Title: "The Office (US)", Class: "episode", Sequence: "2", Index: 1}},
		{"file-year-kept-over-folder", "/mnt/user/tv/Doctor Who/Doctor.Who.2005.S01E01.mkv",
			sdk.ParsedMedia{Title: "Doctor Who", Year: 2005, Class: "episode", Sequence: "1", Index: 1}},
		// Real paths from the owner's server (CORE-4050).
		{"office-us-lowercase-file", "/mnt/user/tv/The Office (US)/Season 9/the.office.us.s09e23.1080p.bluray.x264-rovers.mkv",
			sdk.ParsedMedia{Title: "The Office (US)", Class: "episode", Sequence: "9", Index: 23}},
		{"accented-folder", "/mnt/user/tv/The Murder of JonBenét Ramsey/The.Murder.of.JonBenet.Ramsey.S01E06.1080p.NF.WEB-DL.DDP5.1.Atmos.H.264-RAWR.mkv",
			sdk.ParsedMedia{Title: "The Murder of JonBenét Ramsey", Class: "episode", Sequence: "1", Index: 6}},
		{"file-region-folder-year", "/mnt/user/tv/Yellowstone (2018)/yellowstone.us.s01e09.1080p.bluray.x264-rovers.mkv",
			sdk.ParsedMedia{Title: "Yellowstone", Year: 2018, Class: "episode", Sequence: "1", Index: 9}},
		{"file-release-prefix-folder-year", "/mnt/user/tv/Yellowstone (2018)/gi6-yellowstone-2018-s04e10-1080p.mkv",
			sdk.ParsedMedia{Title: "Yellowstone", Year: 2018, Class: "episode", Sequence: "4", Index: 10}},
		{"spin-off-in-franchise-folder", "/mnt/user/tv/Star Trek/Star.Trek.Discovery.S01E01.mkv",
			sdk.ParsedMedia{Title: "Star Trek Discovery", Class: "episode", Sequence: "1", Index: 1}},
		// Folders that must not take over the file's name (review of CORE-4050).
		{"spin-off-in-parent-folder", "/mnt/user/tv/The Walking Dead (2010)/Fear.the.Walking.Dead.S01E01.mkv",
			sdk.ParsedMedia{Title: "Fear the Walking Dead", Class: "episode", Sequence: "1", Index: 1}},
		{"short-folder-keeps-title-word", "/mnt/user/tv/Simpsons/The.Simpsons.S01E01.mkv",
			sdk.ParsedMedia{Title: "The Simpsons", Class: "episode", Sequence: "1", Index: 1}},
		{"country-folder", "/mnt/user/tv/UK/Top.Gear.UK.S01E01.mkv",
			sdk.ParsedMedia{Title: "Top Gear UK", Class: "episode", Sequence: "1", Index: 1}},
		{"file-country-kept-without-folder-year", "/mnt/user/tv/The Office/The.Office.UK.S01E01.mkv",
			sdk.ParsedMedia{Title: "The Office UK", Class: "episode", Sequence: "1", Index: 1}},
		{"collection-folder", "/mnt/user/tv/Friends Complete Series/Friends.S01E01.mkv",
			sdk.ParsedMedia{Title: "Friends", Class: "episode", Sequence: "1", Index: 1}},
		{"bracketed-note-folder", "/mnt/user/tv/Naruto (Dub)/Naruto.S01E01.mkv",
			sdk.ParsedMedia{Title: "Naruto", Class: "episode", Sequence: "1", Index: 1}},
		{"bracketed-collection-folder", "/mnt/user/tv/Friends (Complete Series)/Friends.S01E01.mkv",
			sdk.ParsedMedia{Title: "Friends", Class: "episode", Sequence: "1", Index: 1}},
		{"bracketed-quality-folder", "/mnt/user/tv/Friends [1080p]/Friends.S01E01.mkv",
			sdk.ParsedMedia{Title: "Friends", Class: "episode", Sequence: "1", Index: 1}},
		{"note-folder", "/mnt/user/tv/Sherlock BBC/Sherlock.S01E01.mkv",
			sdk.ParsedMedia{Title: "Sherlock", Class: "episode", Sequence: "1", Index: 1}},
		{"season-folder-in-library-root", "/mnt/user/tv/Season 01/Mad.TV.S01E01.mkv",
			sdk.ParsedMedia{Title: "Mad TV", Class: "episode", Sequence: "1", Index: 1}},
		// A folder that does not contain the file's series in order is a
		// collection or a mislabel, not a better spelling: the file wins.
		{"unrelated-folder-ignored", "/mnt/user/tv/Comedy/Brooklyn.Nine-Nine.S01E01.mkv",
			sdk.ParsedMedia{Title: "Brooklyn Nine-Nine", Class: "episode", Sequence: "1", Index: 1}},
		{"folder-with-many-extra-words-ignored", "/mnt/user/tv/The Office Complete Series Box Set Extras/The.Office.S01E01.mkv",
			sdk.ParsedMedia{Title: "The Office", Class: "episode", Sequence: "1", Index: 1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parser.Parse(tc.path, sdk.ParseProbe{})
			if !ok {
				t.Fatalf("Parse(%q) not ok", tc.path)
			}
			if got.Title != tc.want.Title || got.Year != tc.want.Year || got.Class != tc.want.Class ||
				got.Sequence != tc.want.Sequence || got.Index != tc.want.Index {
				t.Fatalf("Parse(%q) = {%q %d %q %q %d}, want {%q %d %q %q %d}", tc.path,
					got.Title, got.Year, got.Class, got.Sequence, got.Index,
					tc.want.Title, tc.want.Year, tc.want.Class, tc.want.Sequence, tc.want.Index)
			}
		})
	}
}

// TestScoreSeriesFolderTitles pins the scores the owner saw on the Unmatched
// page: with the show folder's title the exact catalog entry auto-applies.
func TestScoreSeriesFolderTitles(t *testing.T) {
	parser, scorer := filmtv.New(), filmtv.NewScorer()
	cases := []struct {
		name, path string
		cand       sdk.Candidate
		min, max   float64
	}{
		{"dogs-exact-folder-title", "/mnt/user/tv/Dogs Behaving (Very) Badly/Dogs.Behaving.Badly.S07E13.mkv",
			sdk.Candidate{Title: "Dogs Behaving (Very) Badly", Year: 2019}, filmtv.AutoApplyThreshold, 1},
		{"office-us-folder-picks-us", "/mnt/user/tv/The Office (US)/The.Office.S02E01.mkv",
			sdk.Candidate{Title: "The Office (US)", Year: 2005}, filmtv.AutoApplyThreshold, 1},
		{"office-us-folder-not-uk", "/mnt/user/tv/The Office (US)/The.Office.S02E01.mkv",
			sdk.Candidate{Title: "The Office (UK)", Year: 2001}, 0, filmtv.AutoApplyThreshold - 0.01},
		{"office-year-picks-us", "/mnt/user/tv/The Office (2005)/The.Office.S02E01.mkv",
			sdk.Candidate{Title: "The Office (US)", Year: 2005}, filmtv.AutoApplyThreshold, 1},
		{"jonbenet-accent-folded", "/mnt/user/tv/The Murder of JonBenét Ramsey/The.Murder.of.JonBenet.Ramsey.S01E06.mkv",
			sdk.Candidate{Title: "The Murder of JonBenét Ramsey", Year: 2016}, filmtv.AutoApplyThreshold, 1},
		{"yellowstone-folder-year", "/mnt/user/tv/Yellowstone (2018)/yellowstone.us.s01e09.1080p.bluray.x264-rovers.mkv",
			sdk.Candidate{Title: "Yellowstone", Year: 2018}, filmtv.AutoApplyThreshold, 1},
		{"yellowstone-not-documentary", "/mnt/user/tv/Yellowstone (2018)/yellowstone.us.s01e09.1080p.bluray.x264-rovers.mkv",
			sdk.Candidate{Title: "World Natural Heritage USA: Yellowstone National Park", Year: 2009}, 0, filmtv.AutoApplyThreshold - 0.01},
		{"office-year-not-uk", "/mnt/user/tv/The Office (2005)/The.Office.S02E01.mkv",
			sdk.Candidate{Title: "The Office (UK)", Year: 2001}, 0, filmtv.AutoApplyThreshold - 0.01},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, ok := parser.Parse(tc.path, sdk.ParseProbe{})
			if !ok {
				t.Fatalf("Parse(%q) not ok", tc.path)
			}
			got := scorer.Score(tc.cand, parsed)
			if got < tc.min || got > tc.max {
				t.Fatalf("Score(%q vs %q) = %.2f, want in [%.2f, %.2f]", parsed.Title, tc.cand.Title, got, tc.min, tc.max)
			}
		})
	}
}
