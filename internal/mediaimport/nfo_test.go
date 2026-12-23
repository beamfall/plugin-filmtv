package mediaimport

import (
	"strings"
	"testing"
)

func TestParseNFOIdentificationLimits(t *testing.T) {
	const id = `<tmdbid>42</tmdbid>`
	for _, tc := range []struct {
		name, body string
		over       bool
	}{
		{"depth at limit", strings.Repeat("<a>", maxNFODepth-1) + id + strings.Repeat("</a>", maxNFODepth-1), false},
		{"depth exceeded", id + strings.Repeat("<a>", maxNFODepth+1) + strings.Repeat("</a>", maxNFODepth+1), true},
		{"nodes at limit", id + strings.Repeat("<a/>", maxNFONodes-1), false},
		{"nodes exceeded", id + strings.Repeat("<a/>", maxNFONodes), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hint, err := ParseNFO(strings.NewReader(tc.body))
			if tc.over {
				if err == nil || len(hint.ExternalIDs) != 0 {
					t.Fatalf("over-limit hint = %+v, error = %v", hint, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			assertExternalIDs(t, hint.ExternalIDs, []ExternalID{{Source: "tmdb", ID: "42"}})
		})
	}
}

func TestParseNFOExtractsUniqueIDsAndParseHints(t *testing.T) {
	input := strings.NewReader(`<?xml version="1.0"?>
<movie>
  <title>Example Item</title>
  <year>2024</year>
  <uniqueid type="tmdb" default="true">12345</uniqueid>
  <uniqueid type="imdb">tt7654321</uniqueid>
  <id>tt1111111</id>
  <tmdbid>67890</tmdbid>
  <url>https://www.themoviedb.org/movie/24680-example</url>
  <url>https://www.imdb.com/title/tt2222222/</url>
</movie>`)

	hint, err := ParseNFO(input)
	if err != nil {
		t.Fatalf("ParseNFO() error = %v", err)
	}

	if hint.Title != "Example Item" {
		t.Fatalf("Title = %q, want Example Item", hint.Title)
	}
	if hint.Year != 2024 {
		t.Fatalf("Year = %d, want 2024", hint.Year)
	}
	assertExternalIDs(t, hint.ExternalIDs, []ExternalID{
		{Source: "tmdb", ID: "12345"},
		{Source: "imdb", ID: "tt7654321"},
		{Source: "imdb", ID: "tt1111111"},
		{Source: "tmdb", ID: "67890"},
		{Source: "tmdb", ID: "24680"},
		{Source: "imdb", ID: "tt2222222"},
	})
}

func TestParseNFOHandlesCommonKodiItemShapes(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  ParseHint
	}{
		{
			name: "episodic root",
			input: `<episodedetails>
  <title>Chapter One</title>
  <aired>2023-03-04</aired>
  <uniqueid type="tvdb">777</uniqueid>
  <uniqueid type="tmdb">888</uniqueid>
</episodedetails>`,
			want: ParseHint{
				Title: "Chapter One",
				Year:  2023,
				ExternalIDs: []ExternalID{
					{Source: "tvdb", ID: "777"},
					{Source: "tmdb", ID: "888"},
				},
			},
		},
		{
			name: "container root",
			input: `<tvshow>
  <title>Example Container</title>
  <premiered>2022-10-09</premiered>
  <uniqueid type="tvdb">333</uniqueid>
  <url>https://thetvdb.com/series/example-container</url>
</tvshow>`,
			want: ParseHint{
				Title: "Example Container",
				Year:  2022,
				ExternalIDs: []ExternalID{
					{Source: "tvdb", ID: "333"},
					{Source: "tvdb", ID: "example-container"},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseNFO(strings.NewReader(tt.input))
			if err != nil {
				t.Fatalf("ParseNFO() error = %v", err)
			}
			if got.Title != tt.want.Title || got.Year != tt.want.Year {
				t.Fatalf("ParseNFO() = title %q year %d, want title %q year %d", got.Title, got.Year, tt.want.Title, tt.want.Year)
			}
			assertExternalIDs(t, got.ExternalIDs, tt.want.ExternalIDs)
		})
	}
}

// TestParseNFOIgnoresDateAddedAsYearHint asserts <dateadded> (a
// library-insertion timestamp, not a release date) is never used as a Year
// hint: an NFO with only <dateadded> must yield Year 0, not the insertion
// year.
func TestParseNFOIgnoresDateAddedAsYearHint(t *testing.T) {
	input := strings.NewReader(`<movie>
  <title>Old Film</title>
  <dateadded>2024-01-15 10:00:00</dateadded>
</movie>`)

	hint, err := ParseNFO(input)
	if err != nil {
		t.Fatalf("ParseNFO() error = %v", err)
	}
	if hint.Year != 0 {
		t.Fatalf("Year = %d, want 0 (dateadded must not be used as a year hint)", hint.Year)
	}
}

func TestParseNFORejectsMalformedXML(t *testing.T) {
	_, err := ParseNFO(strings.NewReader(`<movie><title>broken`))
	if err == nil {
		t.Fatal("ParseNFO() error = nil, want malformed XML error")
	}
}

// TestParseNFOReadsDeclaredSingleByteEncodings pins that an NFO declaring
// ISO-8859-1 or Windows-1252 (valid XML that Kodi-era tools write) yields its
// hint instead of failing the decode with "CharsetReader is nil".
func TestParseNFOReadsDeclaredSingleByteEncodings(t *testing.T) {
	for _, encoding := range []string{"ISO-8859-1", "windows-1252"} {
		input := "<?xml version=\"1.0\" encoding=\"" + encoding + "\"?>\n" +
			"<movie><title>Am\xe9lie</title><year>2001</year><uniqueid type=\"imdb\">tt0211915</uniqueid></movie>"
		hint, err := ParseNFO(strings.NewReader(input))
		if err != nil {
			t.Fatalf("%s: ParseNFO() error = %v", encoding, err)
		}
		if hint.Title != "Am\u00e9lie" || hint.Year != 2001 {
			t.Errorf("%s: title %q year %d, want Am\u00e9lie 2001", encoding, hint.Title, hint.Year)
		}
		assertExternalIDs(t, hint.ExternalIDs, []ExternalID{{Source: "imdb", ID: "tt0211915"}})
	}
}

func TestParseNFOExtractsURLOnlyProviderID(t *testing.T) {
	hint, err := ParseNFO(strings.NewReader("https://www.themoviedb.org/movie/603"))
	if err != nil {
		t.Fatalf("ParseNFO() error = %v", err)
	}
	assertExternalIDs(t, hint.ExternalIDs, []ExternalID{{Source: "tmdb", ID: "603"}})
}

func assertExternalIDs(t *testing.T, got, want []ExternalID) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("ExternalIDs length = %d, want %d: %#v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ExternalIDs[%d] = %#v, want %#v; full result %#v", i, got[i], want[i], got)
		}
	}
}
