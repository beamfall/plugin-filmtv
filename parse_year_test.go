package filmtv_test

import (
	"reflect"
	"testing"

	sdk "github.com/beamfall/plugin-sdk"

	filmtv "github.com/beamfall/plugin-filmtv"
)

// TestYearPickerKeepsYearNamedTitles pins the year picker for names whose title
// is or holds a year (CORE-2701): a standalone year with no title text before
// it, or directly followed by another year, stays in the title; a leading
// parenthesized year is the year; title-then-year names are unchanged.
func TestYearPickerKeepsYearNamedTitles(t *testing.T) {
	cases := []struct {
		path string
		want sdk.ParsedMedia
		ok   bool
	}{
		{"/movies/2012.2009.1080p.BluRay.x264.mkv", sdk.ParsedMedia{Title: "2012", Class: "movie", Year: 2009}, true},
		{"/movies/2019 After The Fall Of New York 1983 REMASTERED BDRip x264-GHOULS.mkv", sdk.ParsedMedia{Title: "2019 After The Fall Of New York", Class: "movie", Year: 1983}, true},
		{"/movies/(2000) The Emperor's New Groove.avi", sdk.ParsedMedia{Title: "The Emperor's New Groove", Class: "movie", Year: 2000}, true},
		{"/movies/(2000) The Emperor's New Groove 1080p BluRay.mkv", sdk.ParsedMedia{Title: "The Emperor's New Groove", Class: "movie", Year: 2000}, true},
		{"/movies/[Group] (2000) The Emperor's New Groove.mkv", sdk.ParsedMedia{Title: "The Emperor's New Groove", Class: "movie", Year: 2000}, true},
		{"/movies/(2009) 2012.mkv", sdk.ParsedMedia{Title: "2012", Class: "movie", Year: 2009}, true},
		{"/movies/2001.A.Space.Odyssey.1968.1080p.mkv", sdk.ParsedMedia{Title: "2001 A Space Odyssey", Class: "movie", Year: 1968}, true},
		{"/movies/1917.2019.1080p.BluRay.mkv", sdk.ParsedMedia{Title: "1917", Class: "movie", Year: 2019}, true},
		{"/movies/1984.1984.mkv", sdk.ParsedMedia{Title: "1984", Class: "movie", Year: 1984}, true},
		{"/movies/Blade.Runner.2049.2017.1080p.mkv", sdk.ParsedMedia{Title: "Blade Runner 2049", Class: "movie", Year: 2017}, true},
		{"/movies/Blade Runner 2049 - 2017.mkv", sdk.ParsedMedia{Title: "Blade Runner 2049", Class: "movie", Year: 2017}, true},
		{"/movies/2012.mkv", sdk.ParsedMedia{Title: "2012", Class: "movie"}, true},
		{"/movies/2001.A.Space.Odyssey.1080p.mkv", sdk.ParsedMedia{Title: "2001 A Space Odyssey", Class: "movie"}, true},
		{"/tv/1923/Season 01/1923.S01E01.mkv", sdk.ParsedMedia{Title: "1923", Class: "episode", Sequence: "1", Index: 1}, true},
		{"/movies/(2000).avi", sdk.ParsedMedia{}, false},
		// A leading year must leave a title: otherwise the text before it is the title.
		{"/movies/[REC] (2007).mkv", sdk.ParsedMedia{Title: "[REC]", Class: "movie", Year: 2007}, true},
		{"/movies/[REC] (2007) 1080p BluRay.mkv", sdk.ParsedMedia{Title: "[REC]", Class: "movie", Year: 2007}, true},
		{"/movies/$ (1971).mkv", sdk.ParsedMedia{Title: "$", Class: "movie", Year: 1971}, true},
		{"/movies/[REC].2007.mkv", sdk.ParsedMedia{Title: "[REC]", Class: "movie", Year: 2007}, true},
		{"/movies/[REC] (2007) PROPER.1080p.mkv", sdk.ParsedMedia{Title: "[REC]", Class: "movie", Year: 2007}, true},
		{"/movies/[REC] (2007) [DEADBEEF].mkv", sdk.ParsedMedia{Title: "[REC]", Class: "movie", Year: 2007}, true},
		{"/tv/[REC] (2007) [DEADBEEF]/Season 01/S01E01.mkv", sdk.ParsedMedia{Title: "[REC]", Class: "episode", Year: 2007, Sequence: "1", Index: 1}, true},
		{"/movies/[Group] (2013) DV [DEADBEEF].mkv", sdk.ParsedMedia{Title: "DV", Class: "movie", Year: 2013}, true},
		{"/incoming/[Group] (2018) ReMastered S01E01.mkv", sdk.ParsedMedia{Title: "ReMastered", Class: "episode", Year: 2018, Sequence: "1", Index: 1}, true},
		{"/movies/[REC] 2007-2008-2009.mkv", sdk.ParsedMedia{Title: "[REC]", Class: "movie", Year: 2007}, true},
		{"/tv/[REC] (2007) PROPER.1080p/Season 01/S01E01.mkv", sdk.ParsedMedia{Title: "[REC]", Class: "episode", Year: 2007, Sequence: "1", Index: 1}, true},
		{"/movies/– (2000) The Emperor.mkv", sdk.ParsedMedia{Title: "The Emperor", Class: "movie", Year: 2000}, true},
		{"/movies/[Group (1999)] (2000) The Emperor's New Groove.avi", sdk.ParsedMedia{Title: "The Emperor's New Groove", Class: "movie", Year: 2000}, true},
		// A parenthesis must pair: an unclosed "(2001" is title text (CORE-2747).
		{"/movies/Movie (2001 A Space Odyssey) 1968.mkv", sdk.ParsedMedia{Title: "Movie (2001 A Space Odyssey)", Class: "movie", Year: 1968}, true},
		{"/movies/Spirited Away（2001）.mkv", sdk.ParsedMedia{Title: "Spirited Away", Class: "movie", Year: 2001}, true},
		// A tight rising range is a run of years.
		{"/movies/[REC] 2007-2009.mkv", sdk.ParsedMedia{Title: "[REC]", Class: "movie", Year: 2007}, true},
		{"/movies/Fringe 2008-2013.mkv", sdk.ParsedMedia{Title: "Fringe", Class: "movie", Year: 2008}, true},
		// Episodes: the show folder settles a bare-year series name.
		{"/tv/Doctor Who (2005)/Season 01/2005.S01E01.mkv", sdk.ParsedMedia{Title: "Doctor Who", Class: "episode", Year: 2005, Sequence: "1", Index: 1}, true},
		{"/incoming/Fringe 2008-2013/Fringe 0001.mkv", sdk.ParsedMedia{Title: "Fringe", Class: "episode", Index: 1, AbsoluteOrdinal: 1}, true},
		{"/tv/Show/Season 01/(2000) Show 0001.mkv", sdk.ParsedMedia{Title: "Show", Class: "episode", Year: 2000, Index: 1, AbsoluteOrdinal: 1}, true},
		{"/incoming/[Group] 1923.S01E01.mkv", sdk.ParsedMedia{Title: "1923", Class: "episode", Sequence: "1", Index: 1}, true},
		{"/tv/[REC] (2007)/Season 01/S01E01.mkv", sdk.ParsedMedia{Title: "[REC]", Class: "episode", Year: 2007, Sequence: "1", Index: 1}, true},
		{"/tv/Space 1999/Season 01/Space_1999_0001.mkv", sdk.ParsedMedia{Title: "Space 1999", Class: "episode", Index: 1, AbsoluteOrdinal: 1}, true},
		{"/tv/1923 - 12.mkv", sdk.ParsedMedia{Title: "1923", Class: "episode", Index: 12, AbsoluteOrdinal: 12}, true},
		// CORE-2721: underscore years, series years, group runs and checksums.
		{"/movies/2012_2009_1080p.mkv", sdk.ParsedMedia{Title: "2012", Class: "movie", Year: 2009}, true},
		{"/movies/Blade.Runner.2049.2017_1080p.mkv", sdk.ParsedMedia{Title: "Blade Runner 2049", Class: "movie", Year: 2017}, true},
		{"/movies/Heat_1995_1080p.mkv", sdk.ParsedMedia{Title: "Heat", Class: "movie", Year: 1995}, true},
		{"/tv/Space 1999/Season 01/Space 1999 0001.mkv", sdk.ParsedMedia{Title: "Space 1999", Class: "episode", Index: 1, AbsoluteOrdinal: 1}, true},
		{"/tv/Space 1999/Season 01/Space.1999.0001.mkv", sdk.ParsedMedia{Title: "Space 1999", Class: "episode", Index: 1, AbsoluteOrdinal: 1}, true},
		{"/incoming/Space 1999 0001.mkv", sdk.ParsedMedia{Title: "Space", Class: "movie", Year: 1999}, true},
		{"/tv/Show/Season 01/Show (2011) 0001.mkv", sdk.ParsedMedia{Title: "Show", Year: 2011}, true},
		{"/movies/[Fansub].[Group (1999)] (2000) Title.mkv", sdk.ParsedMedia{Title: "Title", Class: "movie", Year: 2000}, true},
		{"/movies/[Fansub][Group (1999)] (2000) Title.mkv", sdk.ParsedMedia{Title: "Title", Class: "movie", Year: 2000}, true},
		{"/movies/[Group] 2012 (2009).mkv", sdk.ParsedMedia{Title: "2012", Class: "movie", Year: 2009}, true},
		{"/movies/[REC] 2 (2009).mkv", sdk.ParsedMedia{Title: "[REC] 2", Class: "movie", Year: 2009}, true},
		{"/movies/[REC] (2007) PROPER.[DEADBEEF].mkv", sdk.ParsedMedia{Title: "[REC]", Class: "movie", Year: 2007}, true},
		{"/movies/[REC] (2007) REPACK [DEADBEEF] [CAFEBABE].mkv", sdk.ParsedMedia{Title: "[REC]", Class: "movie", Year: 2007}, true},
		{"/movies/[CAFEBABE] (2007) [DEADBEEF].mkv", sdk.ParsedMedia{}, false},
		{"/movies/[CAFEBABE] Heat (1995).mkv", sdk.ParsedMedia{Title: "Heat", Class: "movie", Year: 1995}, true},
		// CORE-2717: a dashed episode after a dashed year.
		{"/tv/Show - 2011 - 12.mkv", sdk.ParsedMedia{Title: "Show", Class: "episode", Year: 2011, Index: 12, AbsoluteOrdinal: 12}, true},
		{"/tv/Show_-_2011_-_12.mkv", sdk.ParsedMedia{Title: "Show", Class: "episode", Year: 2011, Index: 12, AbsoluteOrdinal: 12}, true},
		{"/tv/Show_-_2011.mkv", sdk.ParsedMedia{Title: "Show", Year: 2011}, true},
		{"/tv/Show - 2015.mkv", sdk.ParsedMedia{Title: "Show", Year: 2015}, true},
		{"/movies/Heat - 1995 - 1080.mkv", sdk.ParsedMedia{Title: "Heat", Class: "movie", Year: 1995}, true},
		{"/movies/Heat (1995) - 1080.mkv", sdk.ParsedMedia{Title: "Heat", Class: "movie", Year: 1995, VersionLabel: "1080"}, true},
		{"/tv/Hunter x Hunter (2011) - 12.mkv", sdk.ParsedMedia{Title: "Hunter x Hunter", Class: "episode", Year: 2011, Index: 12, AbsoluteOrdinal: 12}, true},
		// Review round 1: folder context, glued codes, later metadata, an
		// earlier year in the series name, a title word after a scene tag.
		{"/incoming/Space_1999/Space_1999 0001.mkv", sdk.ParsedMedia{Title: "Space 1999", Class: "episode", Index: 1, AbsoluteOrdinal: 1}, true},
		{"/incoming/Show_2011/Show_2011 1e01.mkv", sdk.ParsedMedia{Title: "Show", Class: "episode", Year: 2011, Sequence: "1", Index: 1}, true},
		{"/tv/Space_1999/space1999101.mkv", sdk.ParsedMedia{Title: "Space", Class: "episode", Year: 1999, Sequence: "1", Index: 1}, true},
		{"/tv/Show - 2011 - [Disc - 12 - Bonus].mkv", sdk.ParsedMedia{Title: "Show", Year: 2011}, true},
		{"/tv/Class of 1999 II 2001 0001.mkv", sdk.ParsedMedia{Title: "Class of 1999 II 2001", Class: "episode", Index: 1, AbsoluteOrdinal: 1}, true},
		{"/movies/[Group] (2013) Proper Uncut [DEADBEEF].mkv", sdk.ParsedMedia{Title: "Proper Uncut", Class: "movie", Year: 2013}, true},
		// Review round 2: a leading release year, a colon, a run of years.
		{"/tv/(1975) Space 1999 0001.mkv", sdk.ParsedMedia{Title: "Space 1999", Class: "episode", Year: 1975, Index: 1, AbsoluteOrdinal: 1}, true},
		{"/tv/Space:1999 0001.mkv", sdk.ParsedMedia{Title: "Space:1999", Class: "episode", Index: 1, AbsoluteOrdinal: 1}, true},
		{"/tv/Fringe 2008-2013 0001.mkv", sdk.ParsedMedia{Title: "Fringe", Year: 2008}, true},
		// Review round 3: an en dash run, digits inside a title word. A year
		// after a non-ASCII letter is a year, as findYear reads it (CORE-2726).
		{"/tv/Fringe 2008–2013 0001.mkv", sdk.ParsedMedia{Title: "Fringe", Year: 2008}, true},
		{"/tv/Project X2000 1999 0001.mkv", sdk.ParsedMedia{Title: "Project X2000 1999", Class: "episode", Index: 1, AbsoluteOrdinal: 1}, true},
		{"/tv/Café1999 0001.mkv", sdk.ParsedMedia{Title: "Café1999", Class: "episode", Index: 1, AbsoluteOrdinal: 1}, true},
		// CORE-2726: checksum folders, scene tags before checksums and release
		// tags, letters of any script around a year.
		{"/tv/[DEADBEEF]/Season 01/S01E01.mkv", sdk.ParsedMedia{}, false},
		{"/tv/Show [DEADBEEF]/Season 01/S01E01.mkv", sdk.ParsedMedia{Title: "Show", Class: "episode", Sequence: "1", Index: 1}, true},
		{"/movies/(2007) PROPER.[DEADBEEF].mkv", sdk.ParsedMedia{}, false},
		{"/movies/(2007) PROPER.mkv", sdk.ParsedMedia{}, false},
		{"/movies/(2007) PROPER.[DEADBEEF].1080p.mkv", sdk.ParsedMedia{}, false},
		{"/movies/[REC] (2007) PROPER.[DEADBEEF].1080p.mkv", sdk.ParsedMedia{Title: "[REC]", Class: "movie", Year: 2007}, true},
		{"/movies/[REC] (2007) REPACK [DEADBEEF] x264.mkv", sdk.ParsedMedia{Title: "[REC]", Class: "movie", Year: 2007}, true},
		{"/movies/(2007) Proper Uncut [DEADBEEF].mkv", sdk.ParsedMedia{Title: "Proper Uncut", Class: "movie", Year: 2007}, true},
		// A word after the noise keeps the tag a title; a hyphenated group does
		// not; a scene tag that opens a title leads the name even without a
		// checksum, its trailing "Uncut" read as an edition as it is without
		// the group.
		{"/movies/(2007) PROPER.1080p.Story.mkv", sdk.ParsedMedia{Title: "PROPER", Class: "movie", Year: 2007}, true},
		{"/movies/(2007) PROPER.1080p.x264-GRP.mkv", sdk.ParsedMedia{}, false},
		{"/movies/[REC] (2007) PROPER.1080p.x264-GRP.mkv", sdk.ParsedMedia{Title: "[REC]", Class: "movie", Year: 2007}, true},
		{"/movies/[Group] (2013) Proper Uncut.mkv", sdk.ParsedMedia{Title: "Proper", Class: "movie", Year: 2013}, true},
		{"/movies/(2013) Proper Uncut.mkv", sdk.ParsedMedia{Title: "Proper", Class: "movie", Year: 2013}, true},
		// Stacked scene tags and split codecs are one run of noise; an episode
		// marker ends the span read for it.
		{"/movies/(2007) PROPER.H.264.mkv", sdk.ParsedMedia{}, false},
		{"/movies/(2007) PROPER.REPACK.H.264-GRP.mkv", sdk.ParsedMedia{}, false},
		{"/movies/[REC] (2007) PROPER.REPACK.1080p.mkv", sdk.ParsedMedia{Title: "[REC]", Class: "movie", Year: 2007}, true},
		{"/movies/[REC] (2007) PROPER.1080p.REPACK.REPACK.mkv", sdk.ParsedMedia{Title: "[REC]", Class: "movie", Year: 2007}, true},
		// A release word after the technical tags is noise there too.
		{"/movies/(2007) Proper.H.264.Uncut.mkv", sdk.ParsedMedia{}, false},
		{"/tv/Fringe/Season 01/[Group] (2007) PROPER.1080p.S01E01 - Pilot.mkv", sdk.ParsedMedia{Title: "Fringe", Class: "episode", Year: 2007, Sequence: "1", Index: 1}, true},
		// Show folders read the same way: a checksum hides no year-shaped
		// title, and a bare year before scene noise names no series.
		{"/tv/[DEADBEEF] 1923/Season 01/S01E01.mkv", sdk.ParsedMedia{Title: "1923", Class: "episode", Sequence: "1", Index: 1}, true},
		{"/tv/(2007) PROPER.[DEADBEEF].1080p/Season 01/S01E01.mkv", sdk.ParsedMedia{}, false},
		{"/tv/(2007) PROPER/Season 01/S01E01.mkv", sdk.ParsedMedia{}, false},
		{"/tv/(2007) Proper Uncut/Season 01/S01E01.mkv", sdk.ParsedMedia{Title: "Proper Uncut", Class: "episode", Year: 2007, Sequence: "1", Index: 1}, true},
		{"/tv/Show (2011) Café1999 0001.mkv", sdk.ParsedMedia{Title: "Show", Year: 2011}, true},
		{"/tv/Show (2011) Café1999 0001.mkv", sdk.ParsedMedia{Title: "Show", Year: 2011}, true},
		{"/movies/Amélie2001.mkv", sdk.ParsedMedia{Title: "Amélie2001", Class: "movie"}, true},
		{"/movies/Amélie (2001).mkv", sdk.ParsedMedia{Title: "Amélie", Class: "movie", Year: 2001}, true},
		{"/movies/2001été (2019).mkv", sdk.ParsedMedia{Title: "2001été", Class: "movie", Year: 2019}, true},
		// CORE-2731: a hyphen-split tag ("WEB-DL") is no release group, scene
		// noise before an episode marker names no series, a leading checksum is
		// no release group, and a checksum keeps a release word before it.
		{"/movies/[REC] (2007) PROPER.REPACK.WEB-DL.mkv", sdk.ParsedMedia{Title: "[REC]", Class: "movie", Year: 2007}, true},
		{"/movies/(2007) PROPER.WEB-DL-GRP.mkv", sdk.ParsedMedia{}, false},
		{"/movies/Movie.WEB-DL.mkv", sdk.ParsedMedia{Title: "Movie", Class: "movie"}, true},
		{"/tv/Fringe/Season 01/(2007) PROPER.1080p.S01E01 - Pilot.mkv", sdk.ParsedMedia{Title: "Fringe", Class: "episode", Year: 2007, Sequence: "1", Index: 1}, true},
		{"/tv/Fringe/Season 01/(2007) PROPER.S01E01.mkv", sdk.ParsedMedia{Title: "Fringe", Class: "episode", Year: 2007, Sequence: "1", Index: 1}, true},
		{"/tv/Fringe/Season 01/(2007) Pilot.S01E01.mkv", sdk.ParsedMedia{Title: "Pilot", Class: "episode", Year: 2007, Sequence: "1", Index: 1}, true},
		{"/movies/[DEADBEEF] 1923.mkv", sdk.ParsedMedia{Title: "1923", Class: "movie"}, true},
		{"/movies/[DEADBEEF].2007.mkv", sdk.ParsedMedia{Title: "2007", Class: "movie"}, true},
		{"/movies/[DEADBEEF] Movie [CAFEBABE].mkv", sdk.ParsedMedia{Title: "Movie", Class: "movie"}, true},
		{"/movies/[DEADBEEF] Movie 1999.mkv", sdk.ParsedMedia{Title: "Movie", Class: "movie", Year: 1999}, true},
		{"/movies/[Group] 1923.mkv", sdk.ParsedMedia{Title: "[Group]", Class: "movie", Year: 1923}, true},
		{"/movies/[Group][DEADBEEF] 1923.mkv", sdk.ParsedMedia{Title: "[Group]", Class: "movie", Year: 1923}, true},
		{"/movies/Movie Uncut [DEADBEEF].mkv", sdk.ParsedMedia{Title: "Movie Uncut", Class: "movie"}, true},
		{"/movies/Movie Uncut.mkv", sdk.ParsedMedia{Title: "Movie", Class: "movie"}, true},
		// The leading checksum is still episode context, a one-word title after
		// it is not cut as an edition word, a checksum after a leading year
		// exposes no release group, and release tags alone before an episode
		// marker name no series.
		{"/downloads/[DEADBEEF] Naruto - 001.mkv", sdk.ParsedMedia{Title: "Naruto", Class: "episode", Index: 1, AbsoluteOrdinal: 1}, true},
		{"/movies/[DEADBEEF] Uncut.mkv", sdk.ParsedMedia{Title: "Uncut", Class: "movie"}, true},
		{"/movies/(2007) [DEADBEEF]-YIFY.mkv", sdk.ParsedMedia{}, false},
		{"/tv/Fringe/Season 01/(2007) 1080p.WEB-DL.S01E01 - Pilot.mkv", sdk.ParsedMedia{Title: "Fringe", Class: "episode", Year: 2007, Sequence: "1", Index: 1}, true},
		{"/tv/Fringe/Season 01/(2007) ReMastered.S01E01.mkv", sdk.ParsedMedia{Title: "ReMastered", Class: "episode", Year: 2007, Sequence: "1", Index: 1}, true},
		{"/downloads/(2007) [1080p] Fringe S01E01.mkv", sdk.ParsedMedia{Title: "Fringe", Class: "episode", Year: 2007, Sequence: "1", Index: 1}, true},
		{"/tv/Fringe/Season 01/(2007) [DEADBEEF].S01E01.mkv", sdk.ParsedMedia{Title: "Fringe", Class: "episode", Year: 2007, Sequence: "1", Index: 1}, true},
		{"/movies/(2007) [DEADBEEF] Zodiac.mkv", sdk.ParsedMedia{Title: "Zodiac", Class: "movie", Year: 2007}, true},
		{"/movies/(2007) [DEADBEEF] Zodiac [CAFEBABE] Extra.mkv", sdk.ParsedMedia{Title: "Zodiac", Class: "movie", Year: 2007}, true},
		{"/movies/[DEADBEEF] [REC] 2.mkv", sdk.ParsedMedia{Title: "[REC] 2", Class: "movie"}, true},
		{"/movies/[DEADBEEF][CAFEBABE] Movie.mkv", sdk.ParsedMedia{Title: "Movie", Class: "movie"}, true},
		{"/tv/Other/Season 01/(2007) DD5.1.S01E01.mkv", sdk.ParsedMedia{Title: "Other", Class: "episode", Year: 2007, Sequence: "1", Index: 1}, true},
		{"/tv/Other/Season 01/(2007) PROPER.WEB-DL-GRP.S01E01.mkv", sdk.ParsedMedia{Title: "Other", Class: "episode", Year: 2007, Sequence: "1", Index: 1}, true},
		{"/tv/Fringe/Season 01/(2007) PROPER.1080pS01E01.mkv", sdk.ParsedMedia{Title: "Fringe", Class: "episode", Year: 2007, Sequence: "1", Index: 1}, true},
		{"/tv/Fringe/Season 01/(2007) Proper Uncut S01E01.mkv", sdk.ParsedMedia{Title: "Proper Uncut", Class: "episode", Year: 2007, Sequence: "1", Index: 1}, true},
		{"/downloads/(2007) [DEADBEEF] Naruto - 001.mkv", sdk.ParsedMedia{Title: "Naruto", Class: "episode", Year: 2007, Index: 1, AbsoluteOrdinal: 1}, true},
		{"/movies/(2007) [DEADBEEF] [CAFEBABE] Zodiac.mkv", sdk.ParsedMedia{Title: "Zodiac", Class: "movie", Year: 2007}, true},
		{"/movies/[DEADBEEF]-YIFY.mkv", sdk.ParsedMedia{}, false},
		{"/downloads/(2007) [1080p] [Fansub] Naruto S01E01.mkv", sdk.ParsedMedia{Title: "Naruto", Class: "episode", Year: 2007, Sequence: "1", Index: 1}, true},
		{"/downloads/(2007) [1080p] (Un)Well S01E01.mkv", sdk.ParsedMedia{Title: "(Un)Well", Class: "episode", Year: 2007, Sequence: "1", Index: 1}, true},
		{"/downloads/(2007) 1080p.8.Simple.Rules.S01E01.mkv", sdk.ParsedMedia{Title: "1080p 8 Simple Rules", Class: "episode", Year: 2007, Sequence: "1", Index: 1}, true},
		{"/movies/[DEADBEEF] (2007) [CAFEBABE] Zodiac.mkv", sdk.ParsedMedia{Title: "Zodiac", Class: "movie", Year: 2007}, true},
		{"/downloads/[DEADBEEF] - Naruto - 001.mkv", sdk.ParsedMedia{Title: "Naruto", Class: "episode", Index: 1, AbsoluteOrdinal: 1}, true},
		{"/movies/(1776) [DEADBEEF] Bonus.mkv", sdk.ParsedMedia{Title: "(1776)", Class: "movie"}, true},
		{"/movies/[DEADBEEF] (2007)-Uncut.mkv", sdk.ParsedMedia{Title: "Uncut", Class: "movie", Year: 2007}, true},
		{"/movies/-Fringe (2008).mkv", sdk.ParsedMedia{Title: "Fringe", Class: "movie", Year: 2008}, true},
		{"/tv/Fringe/Season 01/(2007) H.264.S01E01.mkv", sdk.ParsedMedia{Title: "Fringe", Class: "episode", Year: 2007, Sequence: "1", Index: 1}, true},
		{"/downloads/(2007) [WEB] RIP S01E01.mkv", sdk.ParsedMedia{Title: "RIP", Class: "episode", Year: 2007, Sequence: "1", Index: 1}, true},
		{"/tv/Fringe (2008)/Season 01/(2007) DD5.1.S01E01.mkv", sdk.ParsedMedia{Title: "Fringe", Class: "episode", Year: 2008, Sequence: "1", Index: 1}, true},
		// Controls: a title before the year keeps the old reading.
		{"/movies/1917 (2019).mkv", sdk.ParsedMedia{Title: "1917", Class: "movie", Year: 2019}, true},
		{"/movies/2001 A Space Odyssey (1968).mkv", sdk.ParsedMedia{Title: "2001 A Space Odyssey", Class: "movie", Year: 1968}, true},
		{"/movies/Blade Runner 2049 (2017).mkv", sdk.ParsedMedia{Title: "Blade Runner 2049", Class: "movie", Year: 2017}, true},
		{"/movies/2012 (2009) - 1080p.mkv", sdk.ParsedMedia{Title: "2012", Class: "movie", Year: 2009, VersionLabel: "1080p"}, true},
		{"/movies/Heat.1995.1080p.mkv", sdk.ParsedMedia{Title: "Heat", Class: "movie", Year: 1995}, true},
	}
	parser := filmtv.New()
	for _, c := range cases {
		got, ok := parser.Parse(c.path, sdk.ParseProbe{})
		if ok != c.ok || ok && !reflect.DeepEqual(got, c.want) {
			t.Errorf("Parse(%q) = %+v, %v; want %+v, %v", c.path, got, ok, c.want, c.ok)
		}
	}
}
