package filmtv_test

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	sdk "github.com/beamfall/plugin-sdk"
	"github.com/beamfall/plugin-sdk/filetemplate"
	"github.com/beamfall/plugin-sdk/sdktest"

	filmtv "github.com/beamfall/plugin-filmtv"
)

func seasonRel(showTitle, seasonNum string) map[string]filetemplate.RelationValue {
	return map[string]filetemplate.RelationValue{
		filmtv.SeasonEpisodeRelation: {
			Fields: map[string]string{"number": seasonNum},
			Relations: map[string]filetemplate.RelationValue{
				filmtv.SeasonOfRelation: {Title: showTitle},
			},
		},
	}
}

// storedContext is what Core holds for a scanned file: the stored title, which
// for an episode is its code and name, the parsed fields, and the season
// relation hydration creates. rel is relative to the Library root.
func storedContext(t *testing.T, rel string) (filetemplate.Context, sdk.ParsedMedia) {
	t.Helper()
	parser := filmtv.New()
	path := "/library/" + rel
	parsed, ok := parser.Parse(path, sdk.ParseProbe{})
	if !ok {
		t.Fatalf("Parse(%q) refused", path)
	}
	title := parser.MediaTitle(path, sdk.ParseProbe{})
	if title == "" {
		title = parsed.Title
	}
	fields := map[string]string{"class": parsed.Class}
	if parsed.Sequence != "" {
		fields["sequence"] = parsed.Sequence
	}
	if parsed.Index > 0 {
		fields["index"] = strconv.Itoa(parsed.Index)
	}
	if parsed.IndexEnd > 0 {
		fields["index-end"] = strconv.Itoa(parsed.IndexEnd)
	}
	for _, f := range parser.ParseTypedMediaFields(path, sdk.ParseProbe{}) {
		if f.Date.IsZero() {
			fields[f.Name] = f.Text
		} else {
			fields[f.Name] = f.Date.UTC().Format(time.DateOnly)
		}
	}
	ctx := filetemplate.Context{
		Title:        title,
		VersionLabel: parsed.VersionLabel,
		Ext:          strings.TrimPrefix(filepath.Ext(rel), "."),
		MediaFields:  fields,
	}
	if parsed.Year > 0 {
		ctx.Year = strconv.Itoa(parsed.Year)
	}
	if group := filmtv.LocalHydration(path); group.Episode {
		ctx.Relations = seasonRel(group.SeriesTitle, strconv.Itoa(group.SeasonNumber))
	}
	return ctx, parsed
}

func presetRenderer(t *testing.T, id string) *sdk.PresetRenderer {
	t.Helper()
	r, err := filmtv.Bundle().FileManagement.PresetRenderer(id)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestPresetsRenameAndRescan(t *testing.T) {
	mixed := []string{"mixed-standard"}
	numbered := []string{"mixed-standard", "tv-clean", "tv-detailed"}
	for _, c := range []struct {
		name, source, want string
		presets            []string
	}{
		{"film", "Inception.2010.mkv", "Inception (2010)/Inception (2010).mkv", append(mixed, "movie-folder")},
		{"named episode", "Breaking.Bad.S02E03.Bit.by.a.Dead.Bee.mkv",
			"Breaking Bad/Season 02/Breaking Bad - S02E03 - Bit by a Dead Bee.mkv", numbered},
		{"unnamed episode", "Breaking.Bad.S02E04.mkv", "Breaking Bad/Season 02/Breaking Bad - S02E04.mkv", numbered},
		{"double episode", "Show.Name.S01E01-E02-E03.mkv", "Show Name/Season 01/Show Name - S01E01-E03.mkv", numbered},
		{"special", "Show.Name.S00E01.Pilot.mkv", "Show Name/Season 00/Show Name - S00E01 - Pilot.mkv", numbered},
		{"dated episode", "Synthetic Daily 2024-03-18.mkv",
			"Synthetic Daily/Season 2024/Synthetic Daily - 2024-03-18.mkv", append(mixed, "tv-dated")},
		{"absolute episode", "One Piece/One Piece - 012.mkv", "One Piece/Season 01/One Piece - 012.mkv",
			append(numbered, "tv-absolute")},
		{"absolute range", "One Piece/One Piece - 012-013.mkv", "One Piece/Season 01/One Piece - 012-013.mkv", numbered},
		{"absolute episode in a season folder", "One Piece/Season 2/One Piece - 63.mkv",
			"One Piece/Season 02/One Piece - 063.mkv", numbered},
		{"show with a year", "BG.1978.S01E01.Saga.mkv",
			"BG (1978)/Season 01/BG (1978) - S01E01 - Saga.mkv", numbered},
		{"show with a year in its folder", "BG (2003)/Season 1/S01E01.mkv",
			"BG (2003)/Season 01/BG (2003) - S01E01.mkv", numbered},
		{"absolute episode of a show with a year", "BG (2003)/Season 01/BG (2003) - 63.mkv",
			"BG (2003)/Season 01/BG (2003) - 063.mkv", append(numbered, "tv-absolute")},
		{"dated episode of a show with a year", "Synthetic Daily (2019) 2023 03 05 - Finale.mkv",
			"Synthetic Daily (2019)/Season 2023/Synthetic Daily (2019) - 2023-03-05 - Finale.mkv", append(mixed, "tv-dated")},
	} {
		for _, id := range c.presets {
			ctx, source := storedContext(t, c.source)
			got, ok := presetRenderer(t, id).Render(ctx)
			if !ok || got.Path != c.want {
				t.Errorf("%s, %s: Render = %q, %v; want %q", c.name, id, got.Path, ok, c.want)
				continue
			}
			again, renamed := storedContext(t, got.Path)
			if second, ok := presetRenderer(t, id).Render(again); !ok || second.Path != got.Path {
				t.Errorf("%s, %s: second Render = %q, %v; want %q", c.name, id, second.Path, ok, got.Path)
			}
			if renamed.Class != source.Class || renamed.Title != source.Title || renamed.Sequence != source.Sequence ||
				renamed.Index != source.Index || renamed.IndexEnd != source.IndexEnd ||
				renamed.AbsoluteOrdinal != source.AbsoluteOrdinal {
				t.Errorf("%s, %s: rescan = %+v, want the identity of %+v", c.name, id, renamed, source)
			}
		}
	}
}

// An air date or year from an NFO or a provider describes the episode, not the
// file. It neither turns a numbered file into a dated one, nor redates a dated
// one, nor adds a year to a show whose files carry none.
func TestPresetsKeepWhatTheFileSays(t *testing.T) {
	for _, c := range []struct{ source, aired, want string }{
		{"One Piece/One Piece - 063.mkv", "2001-02-21", "One Piece/Season 01/One Piece - 063.mkv"},
		{"Synthetic Daily 2024-03-18.mkv", "2024-03-17", "Synthetic Daily/Season 2024/Synthetic Daily - 2024-03-18.mkv"},
		{"Synthetic Daily 2024-01-01.mkv", "2023-12-31", "Synthetic Daily/Season 2024/Synthetic Daily - 2024-01-01.mkv"},
		{"Breaking Bad/Season 02/Breaking Bad - S02E04.mkv", "2009-03-29", "Breaking Bad/Season 02/Breaking Bad - S02E04.mkv"},
	} {
		ctx, _ := storedContext(t, c.source)
		ctx.MediaFields[filmtv.AirDateField] = c.aired
		ctx.Year = c.aired[:4]
		if got, ok := presetRenderer(t, "mixed-standard").Render(ctx); !ok || got.Path != c.want {
			t.Errorf("%s aired %s: Render = %q, %v; want %q", c.source, c.aired, got.Path, ok, c.want)
		}
	}
	// tv-dated names only files that carry a date.
	numbered, _ := storedContext(t, "Breaking.Bad.S02E04.mkv")
	numbered.MediaFields[filmtv.AirDateField] = "2009-03-29"
	if got, ok := presetRenderer(t, "tv-dated").Render(numbered); ok {
		t.Errorf("tv-dated named a numbered episode %q", got.Path)
	}
}

func TestPresetsLeaveOtherClassesAlone(t *testing.T) {
	film, _ := storedContext(t, "Inception.2010.mkv")
	episode, _ := storedContext(t, "Breaking.Bad.S02E03.mkv")
	orphan := episode
	orphan.Relations = nil
	for _, preset := range filmtv.Bundle().FileManagement.Presets {
		if got, ok := presetRenderer(t, preset.ID).Render(orphan); ok {
			t.Errorf("%s named an episode with no season: %q", preset.ID, got.Path)
		}
	}
	for _, c := range []struct {
		id  string
		ctx filetemplate.Context
	}{{"movie-folder", episode}, {"movie-flat", episode}, {"tv-clean", film}, {"tv-absolute", episode}} {
		if got, ok := presetRenderer(t, c.id).Render(c.ctx); ok {
			t.Errorf("%s named a %s: %q", c.id, c.ctx.MediaFields["class"], got.Path)
		}
	}
}

func TestFileManagementConformance(t *testing.T) {
	bundle := filmtv.Bundle()
	if err := sdk.ValidateBundle(bundle); err != nil {
		t.Fatalf("sdk.ValidateBundle: %v", err)
	}

	sdktest.RunFileManagementConformance(t, bundle, []sdktest.FileManagementFixture{
		{
			Name:     "mixed-standard movie",
			PresetID: "mixed-standard",
			Context: filetemplate.Context{
				Title:       "Inception",
				Year:        "2010",
				Ext:         "mkv",
				MediaFields: map[string]string{"class": "movie"},
			},
			WantPath: "Inception (2010)/Inception (2010).mkv",
		},
		{
			Name:     "mixed-standard episode",
			PresetID: "mixed-standard",
			Context: filetemplate.Context{
				Title:       "S01E01 · Pilot",
				MediaFields: map[string]string{"class": "episode", "sequence": "1", "index": "1"},
				Year:        "2008",
				Ext:         "mkv",
				Relations:   seasonRel("Breaking Bad", "1"),
			},
			WantPath: "Breaking Bad/Season 01/Breaking Bad - S01E01.mkv",
		},
		{
			Name:     "tv-clean full episode",
			PresetID: "tv-clean",
			Context: filetemplate.Context{
				Year: "2008",
				Ext:  "mkv",
				MediaFields: map[string]string{
					"class":                  "episode",
					"sequence":               "1",
					"index":                  "1",
					filmtv.EpisodeTitleField: "Pilot",
				},
				Relations: seasonRel("Breaking Bad", "1"),
			},
			WantPath: "Breaking Bad/Season 01/Breaking Bad - S01E01 - Pilot.mkv",
		},
		{
			Name:     "tv-clean show year from the file",
			PresetID: "tv-clean",
			Context: filetemplate.Context{
				MediaFields: map[string]string{"class": "episode", "sequence": "1", "index": "1", filmtv.FileShowYearField: "1978"},
				Ext:         "mkv",
				Relations:   seasonRel("BG", "1"),
			},
			WantPath: "BG (1978)/Season 01/BG (1978) - S01E01.mkv",
		},
		{
			Name:     "tv-clean optional blocks collapse",
			PresetID: "tv-clean",
			Context: filetemplate.Context{
				MediaFields: map[string]string{"class": "episode", "sequence": "2", "index": "12"},
				Ext:         "mp4",
				Relations:   seasonRel("Andor", "2"),
			},
			WantPath: "Andor/Season 02/Andor - S02E12.mp4",
		},
		{
			Name:     "tv-detailed with network and version",
			PresetID: "tv-detailed",
			Context: filetemplate.Context{
				Year:         "2004",
				PartOrdinal:  "1",
				VersionLabel: "1080p",
				Ext:          "mkv",
				MediaFields: map[string]string{
					"class":                  "episode",
					"sequence":               "1",
					"index":                  "3",
					filmtv.EpisodeTitleField: "33",
					"network":                "Syfy",
				},
				Relations: seasonRel("Battlestar Galactica", "1"),
			},
			WantPath: "Battlestar Galactica - Syfy/Season 01/Battlestar Galactica - S01E03 - 33 - 1080p.mkv",
		},
		{
			Name:     "tv-detailed missing required episode ordinal",
			PresetID: "tv-detailed",
			Context: filetemplate.Context{
				Ext:         "mkv",
				PartOrdinal: "2",
				MediaFields: map[string]string{"class": "episode"},
				Relations:   seasonRel("Battlestar Galactica", "1"),
			},
			WantMissingRequired: true,
		},
		{
			Name:     "tv-dated daily show episode",
			PresetID: "tv-dated",
			Context: filetemplate.Context{
				Year: "2024",
				Ext:  "mkv",
				MediaFields: map[string]string{
					"class":                  "episode",
					filmtv.FileDateField:     "2024-03-18",
					filmtv.EpisodeTitleField: "Guest: Interview",
				},
				Relations: seasonRel("The Daily Show", "29"),
			},
			WantPath: "The Daily Show/Season 2024/The Daily Show - 2024-03-18 - Guest - Interview.mkv",
		},
		{
			Name:     "movie-folder with version label",
			PresetID: "movie-folder",
			Context: filetemplate.Context{
				Title:        "Blade Runner",
				Year:         "1982",
				VersionLabel: "Final Cut",
				Ext:          "mkv",
				MediaFields:  map[string]string{"class": "movie"},
			},
			WantPath: "Blade Runner (1982)/Blade Runner (1982) - Final Cut.mkv",
		},
		{
			Name:     "movie-folder without optional year or version",
			PresetID: "movie-folder",
			Context: filetemplate.Context{
				Title:       "Solo: A Film",
				Ext:         "mkv",
				MediaFields: map[string]string{"class": "movie"},
			},
			WantPath: "Solo - A Film/Solo - A Film.mkv",
		},
		{
			Name:     "movie-flat standard",
			PresetID: "movie-flat",
			Context: filetemplate.Context{
				Title:       "Inception",
				Year:        "2010",
				Ext:         "mkv",
				MediaFields: map[string]string{"class": "movie"},
			},
			WantPath: "Inception (2010).mkv",
		},
		{
			Name:     "mixed-standard absolute episode",
			PresetID: "mixed-standard",
			Context: filetemplate.Context{
				Title:       "E12",
				Ext:         "mkv",
				MediaFields: map[string]string{"class": "episode", "index": "12"},
				Relations:   seasonRel("One Piece", "1"),
			},
			WantPath: "One Piece/Season 01/One Piece - 012.mkv",
		},
		{
			Name:     "mixed-standard episode with no season",
			PresetID: "mixed-standard",
			Context: filetemplate.Context{
				Title:       "S01E01",
				Ext:         "mkv",
				MediaFields: map[string]string{"class": "episode", "sequence": "1", "index": "1"},
			},
			WantMissingRequired: true,
		},
	})
}

func TestFileManagementTagWritebackMappings(t *testing.T) {
	fm := filmtv.Bundle().FileManagement
	if fm == nil || fm.TagWriteback == nil {
		t.Fatal("FileManagement.TagWriteback is nil")
	}

	seenWritable := make(map[string]map[string][]string)
	for _, m := range fm.TagWriteback.FieldMappings {
		if !m.Writable {
			continue
		}
		for format, key := range m.FormatKeys {
			if seenWritable[format] == nil {
				seenWritable[format] = make(map[string][]string)
			}
			seenWritable[format][key] = append(seenWritable[format][key], m.Source)
		}
	}

	// A certification such as PG-13 is text. MP4 rtng is a numeric
	// explicit-content advisory, and no current source supplies that value.
	if sources := seenWritable["mp4"]["rtng"]; len(sources) != 0 {
		t.Errorf("unexpected MP4 advisory sources: %v", sources)
	}
	for _, tc := range []struct{ format, key, source string }{
		{"nfo-sidecar", "mpaa", "media.certification"},
		{"mkv", "LAW_RATING", "media.certification"},
		{"mp4", "tvsn", "rel." + filmtv.SeasonEpisodeRelation + ".number"},
		{"mp4", "tves", "media.index"},
		{"nfo-sidecar", "episode", "media.index"},
		{"mkv", "PART_NUMBER", "media.index"},
		{"nfo-sidecar", "tagline", "media.tagline"},
		{"mp4", "tvnn", "media.network"},
	} {
		if got := seenWritable[tc.format][tc.key]; !slices.Equal(got, []string{tc.source}) {
			t.Errorf("%s %s sources = %v, want %s", tc.format, tc.key, got, tc.source)
		}
	}
	for _, tc := range []struct{ format, key, source string }{
		{"mp4", "desc", "media.tagline"},
		{"mkv", "SUMMARY", "media.tagline"},
		{"mkv", "PUBLISHER", "media.network"},
	} {
		if slices.Contains(seenWritable[tc.format][tc.key], tc.source) {
			t.Errorf("%s %s must not be written from %s", tc.format, tc.key, tc.source)
		}
	}

	// Intentional fallback pair: movies write NFO <title> from title; episodes
	// override it with media.episode-title when non-empty.
	wantNFOTitle := []string{"title", "media." + filmtv.EpisodeTitleField}
	gotNFOTitle := seenWritable["nfo-sidecar"]["title"]
	if len(gotNFOTitle) != len(wantNFOTitle) || gotNFOTitle[0] != wantNFOTitle[0] || gotNFOTitle[1] != wantNFOTitle[1] {
		t.Errorf("nfo-sidecar title owners = %v, want %v", gotNFOTitle, wantNFOTitle)
	}

	for format, keys := range seenWritable {
		for key, sources := range keys {
			if len(sources) <= 1 {
				continue
			}
			if format == "nfo-sidecar" && key == "title" {
				continue
			}
			t.Errorf("unintended writable tag collision in format %q on key %q: %v", format, key, sources)
		}
	}
}

func presetTemplate(t *testing.T, id string) *filetemplate.Template {
	t.Helper()
	for _, preset := range filmtv.Bundle().FileManagement.Presets {
		if preset.ID == id {
			tmpl, err := filetemplate.Parse(preset.Template)
			if err != nil {
				t.Fatal(err)
			}
			return tmpl
		}
	}
	t.Fatalf("no preset %q", id)
	return nil
}

func TestMoviePartsRoundTrip(t *testing.T) {
	parser := filmtv.New()
	for _, id := range []string{"mixed-standard", "movie-folder", "movie-flat"} {
		for _, version := range []string{"", "Final Cut", "1080p"} {
			tmpl := presetTemplate(t, id)
			seen := make(map[string]bool)
			for part := 1; part <= 2; part++ {
				source := "Heat (1995) cd" + strconv.Itoa(part) + ".mkv"
				movie, ok := parser.Parse(source, sdk.ParseProbe{})
				if !ok || movie.Class != "movie" || movie.Index != part {
					t.Fatalf("Parse(%q) = %+v, ok=%t", source, movie, ok)
				}
				path := tmpl.Render(filetemplate.Context{
					Title:        movie.Title,
					Year:         strconv.Itoa(movie.Year),
					VersionLabel: version,
					PartOrdinal:  strconv.Itoa(movie.Index),
					Ext:          "mkv",
				}).Path
				if seen[path] {
					t.Fatalf("%s: both parts rendered %q", id, path)
				}
				seen[path] = true
				got, ok := parser.Parse(path, sdk.ParseProbe{})
				if !ok || got.Class != "movie" || got.Title != "Heat" || got.Year != 1995 || got.Index != part || got.PartGroup == "" {
					t.Fatalf("%s: Parse(%q) = %+v, ok=%t", id, path, got, ok)
				}
			}
		}
	}
}

func TestYearlessMovieVersionRoundTrip(t *testing.T) {
	parser := filmtv.New()
	for _, id := range []string{"mixed-standard", "movie-folder", "movie-flat"} {
		for _, version := range []string{
			"Criterion", "Criterion Collection", "Open Matte", "Remastered", "4K Remaster", "4K Remastered",
			"Restored", "Unrated", "Uncut", "Extended", "Extended Cut", "Theatrical", "Director's Cut",
			"Director’s Cut", "Unrated Director's Cut", "Final Cut", "Special Edition", "25th Anniversary Edition",
			"Anniversary Edition", "Collector's Edition", "Ultimate Edition", "IMAX", "Black and White",
			"Fan Edit", "Hybrid", "2160p", "1080p", "720p", "480i", "4K",
		} {
			for _, part := range []string{"", "2"} {
				path := presetTemplate(t, id).Render(filetemplate.Context{
					Title:        "Heat",
					VersionLabel: version,
					PartOrdinal:  part,
					Ext:          "mkv",
				}).Path
				got, ok := parser.Parse(path, sdk.ParseProbe{})
				if !ok || got.Class != "movie" || got.Title != "Heat" || got.VersionLabel != version {
					t.Fatalf("%s: Parse(%q) = %+v, ok=%t", id, path, got, ok)
				}
			}
		}
	}
	// A suffix too long for a version label stays in the title.
	long, ok := parser.Parse("Heat - "+strings.Repeat("Long ", sdk.MaxVersionLabelLen/5+1)+"Cut.mkv", sdk.ParseProbe{})
	if !ok || long.VersionLabel != "" {
		t.Fatalf("Parse = %+v, ok=%t", long, ok)
	}
	// A subtitle is not a version, even one holding a label word.
	for _, title := range []string{
		"Spider-Man - Homecoming", "Heat - Criterion of Truth", "Heat - In the Cut", "Heat - Open Season",
		"Heat - Black", "Heat - Hybrid Theory", "Heat - The Final Edition", "Heat - 25th Hour",
	} {
		got, ok := parser.Parse(title+".mkv", sdk.ParseProbe{})
		if !ok || got.Title != title || got.VersionLabel != "" {
			t.Fatalf("Parse(%q) = %+v, ok=%t", title, got, ok)
		}
	}
}
