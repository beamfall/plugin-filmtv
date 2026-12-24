package filmtv

import sdk "github.com/beamfall/plugin-sdk"

// filmFolderTemplate names a film in a folder of its own.
const filmFolderTemplate = "{title}[ ({year})]/{title}[ ({year})][ - {versionLabel}][ - cd{partOrdinal}].{ext}"

// showName is a show's title with the year its files carry, so that two shows
// of one title keep separate folders. A year known only from metadata is left
// out: it would rename every library whose files have none.
const showName = "{rel.season-episode.season-of.title}[ ({media." + FileShowYearField + "})]"

// fileManagementSpec declares the Film & TV library naming presets, companion
// sidecars, tag writeback mappings, and disk hygiene rules.
//
// A film with no year keeps only the release labels the parser knows through a
// rename: a free-form custom label on it reads as title text.
func fileManagementSpec() *sdk.FileManagementSpec {
	film := func() map[string]string { return map[string]string{"class": "movie"} }
	episode := func() map[string]string { return map[string]string{"class": "episode"} }
	// A file named for a date stays dated, whatever number metadata gives it.
	numbered := func() map[string]string { return map[string]string{"class": "episode", FileDateField: ""} }
	return &sdk.FileManagementSpec{
		StorageBacked:  true,
		FolderUnitMode: "dedicated-media-dir",
		Presets: []sdk.NamingPresetSpec{
			{
				ID:          "mixed-standard",
				DisplayName: sdk.LocaleString{"en": "Mixed Standard", "fr": "Mixte (standard)"},
				FamilyScope: "mixed",
				MediaClass:  "video",
				Template:    filmFolderTemplate,
				Default:     true,
				// An episode's title is its code and name, so episodes are
				// named by the TV patterns.
				AppliesWhen:  film(),
				Alternatives: []string{"tv-clean", "tv-dated"},
			},
			{
				ID:          "tv-clean",
				DisplayName: sdk.LocaleString{"en": "TV Clean", "fr": "Séries (épuré)"},
				FamilyScope: "tvshows",
				MediaClass:  "video",
				Template:    showName + "/Season {rel.season-episode.number|pad:2}/" + showName + " - S{rel.season-episode.number|pad:2}E{media.index|pad:2}[-E{media.index-end|pad:2}][ - {media.episode-title}][ - {versionLabel}].{ext}",

				AppliesWhen:  numbered(),
				Alternatives: []string{"tv-absolute"},
			},
			{
				ID:          "tv-detailed",
				DisplayName: sdk.LocaleString{"en": "TV Detailed", "fr": "Séries (détaillé)"},
				FamilyScope: "tvshows",
				MediaClass:  "video",
				Template:    showName + "[ - {media.network}]/Season {rel.season-episode.number|pad:2}/" + showName + " - S{rel.season-episode.number|pad:2}E{media.index|pad:2}[-E{media.index-end|pad:2}][ - {media.episode-title}][ - {versionLabel}].{ext}",

				AppliesWhen:  numbered(),
				Alternatives: []string{"tv-absolute"},
			},
			{
				ID:          "tv-absolute",
				DisplayName: sdk.LocaleString{"en": "TV Absolute Numbering", "fr": "Séries (numérotation continue)"},
				FamilyScope: "tvshows",
				MediaClass:  "video",
				Template:    showName + "/Season {rel.season-episode.number|pad:2}/" + showName + " - {media.index|pad:3}[-{media.index-end|pad:3}][ - {media.episode-title}][ - {versionLabel}].{ext}",
				// An absolute-numbered episode has no season number of its own.
				AppliesWhen: map[string]string{"class": "episode", "sequence": "", FileDateField: ""},
			},
			{
				ID:          "tv-dated",
				DisplayName: sdk.LocaleString{"en": "TV Dated", "fr": "Séries (daté)"},
				FamilyScope: "tvshows",
				MediaClass:  "video",
				Template:    showName + "/Season {media." + FileDateField + "|year}/" + showName + " - {media." + FileDateField + "|iso}[ - {media.episode-title}][ - {versionLabel}].{ext}",
				AppliesWhen: episode(),
			},
			{
				ID:          "movie-folder",
				DisplayName: sdk.LocaleString{"en": "Movie Folder", "fr": "Film (dossier)"},
				FamilyScope: "films",
				MediaClass:  "video",
				Template:    filmFolderTemplate,
				AppliesWhen: film(),
			},
			{
				ID:          "movie-flat",
				DisplayName: sdk.LocaleString{"en": "Movie Flat", "fr": "Film (à plat)"},
				FamilyScope: "films",
				MediaClass:  "video",
				Template:    "{title}[ ({year})][ - {versionLabel}][ - cd{partOrdinal}].{ext}",
				AppliesWhen: film(),
			},
		},
		CompanionSidecars: []sdk.CompanionSidecarSpec{
			{
				Kind:            "caption",
				MatchMode:       "stem-dot",
				Extensions:      []string{"srt", "vtt", "ass", "ssa", "sub", "idx", "sup"},
				RenameWithMedia: true,
			},
			{
				Kind:            "metadata",
				MatchMode:       "stem-exact",
				Extensions:      []string{"nfo"},
				RenameWithMedia: true,
			},
			{
				Kind:      "artwork",
				MatchMode: "stem-suffix",
				Suffixes: []string{
					"-poster", "-fanart", "-thumb", "-clearlogo",
					"-cover", "-backdrop", "-landscape", "-logo",
					"-banner", "-clearart", "-disc",
				},
				Extensions:      []string{"jpg", "jpeg", "png", "webp"},
				RenameWithMedia: true,
			},
			{
				Kind:       "metadata",
				MatchMode:  "folder-fixed",
				FixedNames: []string{"tvshow.nfo", "season.nfo", "movie.nfo"},
				Extensions: []string{"nfo"},
			},
			{
				Kind:      "artwork",
				MatchMode: "folder-fixed",
				FixedNames: []string{
					"poster", "fanart", "cover", "folder",
					"backdrop", "thumb", "landscape", "banner",
					"clearart", "disc",
				},
				Extensions: []string{"jpg", "jpeg", "png", "webp"},
			},
		},
		TagWriteback: &sdk.TagWritebackSpec{
			Formats:          []string{"nfo-sidecar", "mp4", "mkv"},
			EmbedArtworkSlot: "poster",
			FieldMappings: []sdk.TagFieldMappingSpec{
				{
					// Movies populate title; episodes override NFO <title> below via
					// media.episode-title when present.
					Source:     "title",
					FormatKeys: map[string]string{"nfo-sidecar": "title", "mp4": "©nam", "mkv": "TITLE"},
					MultiValue: "first",
					Writable:   true,
				},
				{
					// Episode NFO files read episode names from <title>, ordered after
					// title so non-empty episode titles override movie/display titles.
					Source:     "media." + EpisodeTitleField,
					FormatKeys: map[string]string{"nfo-sidecar": "title", "mp4": "----:com.apple.iTunes:EPISODE_TITLE", "mkv": "EPISODE_TITLE"},
					MultiValue: "first",
					Writable:   true,
				},
				{
					Source:     "sortTitle",
					FormatKeys: map[string]string{"nfo-sidecar": "sorttitle", "mp4": "sonm", "mkv": "SORT_WITH"},
					MultiValue: "first",
					Writable:   true,
				},
				{
					// Read-only year avoids clobbering full ISO release/air dates.
					Source:     "year",
					FormatKeys: map[string]string{"nfo-sidecar": "year"},
					MultiValue: "first",
					Writable:   false,
				},
				{
					Source:     "media.original-title",
					FormatKeys: map[string]string{"nfo-sidecar": "originaltitle", "mkv": "ORIGINAL_TITLE"},
					MultiValue: "first",
					Writable:   true,
				},
				{
					Source:     "media.tagline",
					FormatKeys: map[string]string{"nfo-sidecar": "tagline"},
					MultiValue: "first",
					Writable:   true,
				},
				{
					Source:     "media.certification",
					FormatKeys: map[string]string{"nfo-sidecar": "mpaa", "mkv": "LAW_RATING"},
					MultiValue: "first",
					Writable:   true,
				},
				{
					Source:     "media.release-date",
					FormatKeys: map[string]string{"nfo-sidecar": "premiered", "mp4": "©day", "mkv": "DATE_RELEASED"},
					MultiValue: "first",
					Writable:   true,
				},
				{
					Source:     "media." + AirDateField,
					FormatKeys: map[string]string{"nfo-sidecar": "aired", "mp4": "----:com.apple.iTunes:AIR_DATE", "mkv": "DATE_AIRED"},
					MultiValue: "first",
					Writable:   true,
				},
				{
					Source:     "media.network",
					FormatKeys: map[string]string{"nfo-sidecar": "network", "mp4": "tvnn"},
					MultiValue: "first",
					Writable:   true,
				},
				{
					Source:     "rel." + SeasonEpisodeRelation + "." + SeasonOfRelation + ".title",
					FormatKeys: map[string]string{"nfo-sidecar": "showtitle", "mp4": "tvsh", "mkv": "SERIES"},
					MultiValue: "first",
					Writable:   true,
				},
				{
					Source:     "rel." + SeasonEpisodeRelation + ".number",
					FormatKeys: map[string]string{"nfo-sidecar": "season", "mp4": "tvsn", "mkv": "SEASON_NUMBER"},
					MultiValue: "first",
					Writable:   true,
				},
				{
					Source:     "media.index",
					FormatKeys: map[string]string{"nfo-sidecar": "episode", "mp4": "tves", "mkv": "PART_NUMBER"},
					MultiValue: "first",
					Writable:   true,
				},
				{
					Source:     "rel.genre-of.title",
					FormatKeys: map[string]string{"nfo-sidecar": "genre", "mp4": "©gen", "mkv": "GENRE"},
					MultiValue: "repeat",
					Writable:   true,
				},
				{
					Source:     "rel.produced.title",
					FormatKeys: map[string]string{"nfo-sidecar": "studio", "mkv": "PRODUCTION_STUDIO"},
					MultiValue: "repeat",
					Writable:   true,
				},
			},
		},
		HygieneRules: &sdk.DiskHygieneSpec{
			JunkGlobs:             []string{"*.url", "*.nzb", "*.srr", "Thumbs.db", ".DS_Store"},
			FlagUnmatchedSidecars: true,
		},
	}
}
