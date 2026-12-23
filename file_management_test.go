package filmtv_test

import (
	"testing"

	sdk "github.com/beamfall/plugin-sdk"
	"github.com/beamfall/plugin-sdk/filetemplate"
	"github.com/beamfall/plugin-sdk/sdktest"

	filmtv "github.com/beamfall/plugin-filmtv"
)

func TestFileManagementConformance(t *testing.T) {
	bundle := filmtv.Bundle()
	if err := sdk.ValidateBundle(bundle); err != nil {
		t.Fatalf("sdk.ValidateBundle: %v", err)
	}

	seasonRel := func(showTitle, seasonNum string) map[string]filetemplate.RelationValue {
		return map[string]filetemplate.RelationValue{
			filmtv.SeasonEpisodeRelation: {
				Fields: map[string]string{"number": seasonNum},
				Relations: map[string]filetemplate.RelationValue{
					filmtv.SeasonOfRelation: {Title: showTitle},
				},
			},
		}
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
				Title:     "S01E01 - Pilot",
				Year:      "2008",
				Ext:       "mkv",
				Relations: seasonRel("Breaking Bad", "1"),
			},
			WantPath: "Breaking Bad/Season 01/S01E01 - Pilot (2008).mkv",
		},
		{
			Name:     "tv-clean full episode",
			PresetID: "tv-clean",
			Context: filetemplate.Context{
				Year:        "2008",
				PartOrdinal: "1",
				Ext:         "mkv",
				MediaFields: map[string]string{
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
				PartOrdinal: "12",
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
				PartOrdinal:  "3",
				VersionLabel: "1080p",
				Ext:          "mkv",
				MediaFields: map[string]string{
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
				Ext:       "mkv",
				Relations: seasonRel("Battlestar Galactica", "1"),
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
