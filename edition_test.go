package filmtv_test

import (
	"slices"
	"testing"

	sdk "github.com/beamfall/plugin-sdk"

	filmtv "github.com/beamfall/plugin-filmtv"
)

func TestEditionFieldDeclared(t *testing.T) {
	b := filmtv.Bundle()
	var found bool
	for _, field := range b.MediaFields {
		if field.Name == filmtv.EditionField {
			found = true
			if field.Type != "text" || !field.Filterable || !field.Searchable {
				t.Fatalf("%s is declared as %+v, want filterable searchable text", filmtv.EditionField, field)
			}
		}
	}
	if !found {
		t.Fatalf("bundle declares no %s Media field", filmtv.EditionField)
	}
	wantLock := sdk.MediaFieldKeyPrefix + filmtv.EditionField
	if !slices.Contains(b.LockableMediaFields, wantLock) {
		t.Fatalf("LockableMediaFields missing %q", wantLock)
	}
}

func TestParseEdition(t *testing.T) {
	parser := filmtv.New()
	cases := []struct {
		name string
		path string
		want string
	}{
		{"directors-cut-dotted", "Kingdom.of.Heaven.2005.Directors.Cut.1080p.BluRay.mkv", "Director's Cut"},
		{"directors-cut-apostrophe", "Kingdom.of.Heaven.2005.Director's.Cut.1080p.mkv", "Director's Cut"},
		{"directors-cut-split-s", "Kingdom.of.Heaven.2005.Director.s.Cut.1080p.mkv", "Director's Cut"},
		{"directors-cut-version-label", "Movies/Movie (2010)/Movie (2010) - Director's Cut.mkv", "Director's Cut"},
		{"extended-dotted", "Aliens.1986.Extended.1080p.BluRay.mkv", "Extended"},
		{"extended-before-year", "Jurassic.World.Dominion.EXTENDED.2022.1080p.mkv", "Extended"},
		{"extended-brackets", "Heat (1995) [Extended].mkv", "Extended"},
		{"theatrical-dotted", "Avatar.2009.Theatrical.Cut.1080p.mkv", "Theatrical"},
		{"theatrical-version-label", "Avatar (2009) - Theatrical.mkv", "Theatrical"},
		{"imax-dotted", "Interstellar.2014.IMAX.2160p.WEB-DL.mkv", "IMAX"},
		{"imax-parens", "Interstellar (2014) (IMAX).mkv", "IMAX"},
		{"unrated-dotted", "Deadpool.2.2018.Unrated.1080p.BluRay.mkv", "Unrated"},
		{"remastered-dotted", "The.Matrix.1999.Remastered.2160p.UHD.BluRay.mkv", "Remastered"},
		{"final-cut-dotted", "Blade.Runner.1982.Final.Cut.1080p.BluRay.mkv", "Final Cut"},
		{"final-cut-edition-tag", "Blade Runner (1982) {edition-Final Cut}.mkv", "Final Cut"},
		{"final-cut-version-label", "Blade Runner (1982) - The Final Cut.mkv", "Final Cut"},
		{"folder-edition-tag", "Movies/Aliens (1986) {edition-Special Edition}/Aliens (1986).mkv", "Special Edition"},
		{"folder-edition-tag-with-resolution", "Movies/Aliens (1986) {edition-Special Edition}/Aliens (1986) - 1080p.mkv", "Special Edition"},
		// Controls: non-edition version labels, title words, episodes, mismatched film folders.
		{"different-film-in-edition-folder", "Movies/Aliens (1986) {edition-Special Edition}/Heat (1995) - 1080p.mkv", ""},
		{"resolution-version-label", "Heat (1995) - 1080p.mkv", ""},
		{"title-final-cut", "The.Final.Cut.2004.1080p.mkv", ""},
		{"title-extended-family", "Extended.Family.2023.1080p.mkv", ""},
		{"episode-not-film-edition", "Show.S01E01.Extended.1080p.mkv", ""},
		{"plain-movie", "The.Matrix.1999.1080p.mkv", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotText string
			for _, field := range parser.ParseMediaFields(tc.path, sdk.ParseProbe{}) {
				if field.Name == filmtv.EditionField {
					gotText = field.Text
				}
			}
			var gotTyped string
			for _, field := range parser.ParseTypedMediaFields(tc.path, sdk.ParseProbe{}) {
				if field.Name == filmtv.EditionField {
					gotTyped = field.Text
				}
			}
			if gotText != tc.want || gotTyped != tc.want {
				t.Errorf("edition of %q = %q (typed %q), want %q", tc.path, gotText, gotTyped, tc.want)
			}
		})
	}
}
