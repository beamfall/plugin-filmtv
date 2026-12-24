package filmtv_test

import (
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

func mixedTemplate(t *testing.T) *filetemplate.Template {
	t.Helper()
	var template string
	for _, preset := range filmtv.Bundle().FileManagement.Presets {
		if preset.Default && preset.FamilyScope == "mixed" {
			template = preset.Template
		}
	}
	tmpl, err := filetemplate.Parse(template)
	if err != nil {
		t.Fatal(err)
	}
	return tmpl
}

func TestMixedDailyRoundTrip(t *testing.T) {
	tmpl := mixedTemplate(t)
	render := func(path string) string {
		t.Helper()
		parser := filmtv.New()
		episode, ok := parser.Parse(path, sdk.ParseProbe{})
		if !ok || episode.Class != "episode" || episode.Sequence != "" || episode.Index != 0 {
			t.Fatalf("expected a dated episode: Parse(%q) = %+v", path, episode)
		}
		fields := make(map[string]string)
		for _, f := range parser.ParseTypedMediaFields(path, sdk.ParseProbe{}) {
			if f.Name == filmtv.AirDateField {
				fields[f.Name] = f.Date.UTC().Format(time.DateOnly)
			}
		}
		return tmpl.Render(filetemplate.Context{Title: episode.Title, Ext: "mkv", MediaFields: fields}).Path
	}
	for _, date := range []string{"2024-03-18", "2024-03-19"} {
		path := render("Synthetic Daily " + date + ".mkv")
		if want := "Synthetic Daily - " + date + ".mkv"; path != want {
			t.Fatalf("rendered %q, want %q", path, want)
		}
		if again := render(path); again != path {
			t.Fatalf("second render = %q, want %q", again, path)
		}
	}
}

func TestMixedDefaultEpisodeRoundTrip(t *testing.T) {
	tmpl := mixedTemplate(t)
	parser := filmtv.New()
	for i, token := range []string{"S02E03", "S02E04"} {
		source := "Breaking.Bad." + token + ".mkv"
		episode, ok := parser.Parse(source, sdk.ParseProbe{})
		if !ok || episode.Title != "Breaking Bad" || episode.Sequence != "2" || episode.Index != i+3 {
			t.Fatalf("Parse(%q) = %+v, ok=%t", source, episode, ok)
		}
		path := tmpl.Render(filetemplate.Context{
			Title:       episode.Title,
			MediaFields: map[string]string{"index": strconv.Itoa(episode.Index)},
			Relations:   seasonRel(episode.Title, episode.Sequence),
			Ext:         "mkv",
		}).Path
		if want := "Breaking Bad/Season 02/Breaking Bad - " + token + ".mkv"; path != want {
			t.Fatalf("rendered %q, want %q", path, want)
		}
		got, ok := parser.Parse(path, sdk.ParseProbe{})
		if !ok || got.Class != "episode" || got.Title != episode.Title || got.Sequence != episode.Sequence || got.Index != episode.Index {
			t.Fatalf("Parse(%q) = %+v, want identity of %+v", path, got, episode)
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
				Title: "Inception",
				Year:  "2010",
				Ext:   "mkv",
			},
			WantPath: "Inception (2010).mkv",
		},
		{
			Name:     "mixed-standard episode",
			PresetID: "mixed-standard",
			Context: filetemplate.Context{
				Title:       "Breaking Bad",
				MediaFields: map[string]string{"index": "1"},
				Year:        "2008",
				Ext:         "mkv",
				Relations:   seasonRel("Breaking Bad", "1"),
			},
			WantPath: "Breaking Bad/Season 01/Breaking Bad (2008) - S01E01.mkv",
		},
		{
			Name:     "tv-clean full episode",
			PresetID: "tv-clean",
			Context: filetemplate.Context{
				Year: "2008",
				Ext:  "mkv",
				MediaFields: map[string]string{
					"index":                  "1",
					filmtv.EpisodeTitleField: "Pilot",
				},
				Relations: seasonRel("Breaking Bad", "1"),
			},
			WantPath: "Breaking Bad/Season 01/Breaking Bad - S01E01 - Pilot.mkv",
		},
		{
			Name:     "tv-clean optional blocks collapse",
			PresetID: "tv-clean",
			Context: filetemplate.Context{
				MediaFields: map[string]string{"index": "12"},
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
				Relations:   seasonRel("Battlestar Galactica", "1"),
			},
			WantPath:            "Battlestar Galactica/Season 01/Battlestar Galactica - S01E.mkv",
			WantMissingRequired: true,
		},
		{
			Name:     "tv-dated daily show episode",
			PresetID: "tv-dated",
			Context: filetemplate.Context{
				Year: "2024",
				Ext:  "mkv",
				MediaFields: map[string]string{
					filmtv.AirDateField:      "2024-03-18",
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
			},
			WantPath: "Blade Runner (1982)/Blade Runner (1982) - Final Cut.mkv",
		},
		{
			Name:     "movie-folder without optional year or version",
			PresetID: "movie-folder",
			Context: filetemplate.Context{
				Title: "Solo: A Film",
				Ext:   "mkv",
			},
			WantPath: "Solo - A Film/Solo - A Film.mkv",
		},
		{
			Name:     "movie-flat standard",
			PresetID: "movie-flat",
			Context: filetemplate.Context{
				Title: "Inception",
				Year:  "2010",
				Ext:   "mkv",
			},
			WantPath: "Inception (2010).mkv",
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

func TestEpisodePresetsRenameAndParse(t *testing.T) {
	parser := filmtv.New()
	source := "Show.Name.S01E01-E02-E03.mkv"
	episode, ok := parser.Parse(source, sdk.ParseProbe{})
	if !ok || episode.Index != 1 || episode.IndexEnd != 3 {
		t.Fatalf("Parse(%q) = %+v, ok=%t", source, episode, ok)
	}
	for _, id := range []string{"mixed-standard", "tv-clean", "tv-detailed"} {
		for _, extra := range []map[string]string{nil, {filmtv.EpisodeTitleField: "Pilot", "network": "Syfy"}} {
			fields := map[string]string{
				"index":     strconv.Itoa(episode.Index),
				"index-end": strconv.Itoa(episode.IndexEnd),
			}
			for name, value := range extra {
				fields[name] = value
			}
			path := presetTemplate(t, id).Render(filetemplate.Context{
				Title:       episode.Title,
				MediaFields: fields,
				Relations:   seasonRel(episode.Title, episode.Sequence),
				Ext:         "mkv",
			}).Path
			got, ok := parser.Parse(path, sdk.ParseProbe{})
			if !ok || got.Class != "episode" || got.Title != episode.Title || got.Sequence != "1" || got.Index != 1 || got.IndexEnd != 3 {
				t.Fatalf("%s: Parse(%q) = %+v, ok=%t", id, path, got, ok)
			}
		}
	}
}

func TestTVDatedRenameAndParse(t *testing.T) {
	parser := filmtv.New()
	path := presetTemplate(t, "tv-dated").Render(filetemplate.Context{
		MediaFields: map[string]string{filmtv.AirDateField: "2024-03-18", filmtv.EpisodeTitleField: "Guest"},
		Relations:   seasonRel("Synthetic Daily", "29"),
		Ext:         "mkv",
	}).Path
	got, ok := parser.Parse(path, sdk.ParseProbe{})
	if !ok || got.Class != "episode" || got.Title != "Synthetic Daily" {
		t.Fatalf("Parse(%q) = %+v, ok=%t", path, got, ok)
	}
	for _, f := range parser.ParseTypedMediaFields(path, sdk.ParseProbe{}) {
		if f.Name == filmtv.AirDateField && f.Date.UTC().Format(time.DateOnly) == "2024-03-18" {
			return
		}
	}
	t.Fatalf("no air date parsed from %q", path)
}
