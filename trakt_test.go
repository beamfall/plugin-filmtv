package filmtv

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestParseTraktCSV(t *testing.T) {
	input := strings.NewReader(`title,watched_at,tmdb,imdb,tvdb
Example Movie,2024-03-04T05:06:07Z,12345,tt7654321,
Example Episode,2024-03-05 06:07:08,,,98765
`)
	got, err := ParseTraktCSV(input)
	if err != nil {
		t.Fatalf("ParseTraktCSV returned error: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d rows, want 2", len(got))
	}
	first := got[0]
	if !first.WatchState.Present || !first.WatchState.Watched {
		t.Fatalf("first watch state = %+v, want watched", first.WatchState)
	}
	want := time.Date(2024, 3, 4, 5, 6, 7, 0, time.UTC)
	if !first.WatchState.OccurredAt.Equal(want) {
		t.Fatalf("first watched_at = %v, want %v", first.WatchState.OccurredAt, want)
	}
	if len(first.ExternalIDs) != 2 || first.ExternalIDs[0].Scheme != SchemeTMDB || first.ExternalIDs[0].Value != "12345" || first.ExternalIDs[1].Scheme != SchemeIMDB {
		t.Fatalf("first external ids = %#v", first.ExternalIDs)
	}
	second := got[1]
	if len(second.ExternalIDs) != 1 || second.ExternalIDs[0].Scheme != SchemeTVDB || second.ExternalIDs[0].Value != "98765" {
		t.Fatalf("second external ids = %#v, want tvdb 98765", second.ExternalIDs)
	}
}

// TestParseTraktCSVIgnoresByteOrderMark pins that a UTF-8 byte order mark (the
// prefix a spreadsheet's "CSV UTF-8" save writes) is not part of the first
// header cell: otherwise a leading "watched_at" or "tmdb" column goes
// unrecognized, losing its values (or, with no other recognized header, the
// header row is read as data).
func TestParseTraktCSVIgnoresByteOrderMark(t *testing.T) {
	for _, header := range []string{"watched_at,tmdb,imdb,tvdb", "tmdb,watched_at"} {
		input := "\ufeff" + header + "\n2024-03-04T05:06:07Z,12345,tt7654321,\n"
		if header == "tmdb,watched_at" {
			input = "\ufeff" + header + "\n12345,2024-03-04T05:06:07Z\n"
		}
		got, err := ParseTraktCSV(strings.NewReader(input))
		if err != nil {
			t.Fatalf("%q: ParseTraktCSV returned error: %v", header, err)
		}
		quoted, err := ParseTraktCSV(strings.NewReader("\ufeff\"" + strings.ReplaceAll(header, ",", "\",\"") + "\"\n" + strings.SplitN(input, "\n", 2)[1]))
		if err != nil || len(quoted) != 1 {
			t.Fatalf("%q: quoted header after BOM: %#v, %v", header, quoted, err)
		}
		if len(got) != 1 {
			t.Fatalf("%q: got %d rows, want 1: %#v", header, len(got), got)
		}
		want := time.Date(2024, 3, 4, 5, 6, 7, 0, time.UTC)
		if !got[0].WatchState.OccurredAt.Equal(want) {
			t.Errorf("%q: watched_at = %v, want %v", header, got[0].WatchState.OccurredAt, want)
		}
		if len(got[0].ExternalIDs) == 0 || got[0].ExternalIDs[0].Scheme != SchemeTMDB || got[0].ExternalIDs[0].Value != "12345" {
			t.Errorf("%q: external ids = %#v, want tmdb 12345 first", header, got[0].ExternalIDs)
		}
	}
}

// TestParseTraktCSVBoundsReadSize asserts an export exceeding maxTraktCSVBytes
// is rejected with an explicit too-large error instead of being silently
// truncated and parsed as if it were a smaller, valid export.
func TestParseTraktCSVBoundsReadSize(t *testing.T) {
	header := "title,watched_at,tmdb,imdb,tvdb\n"
	oversizedRow := strings.Repeat("x", maxTraktCSVBytes)

	got, err := ParseTraktCSV(strings.NewReader(header + oversizedRow))
	if !errors.Is(err, errTraktImportTooLarge) {
		t.Fatalf("ParseTraktCSV() = %#v, err %v, want errTraktImportTooLarge", got, err)
	}
}

// TestParseTraktCSVAllowsRealisticLargeExport asserts a real-world-sized
// Trakt watched-history export (well past the old 64 KB cap, comfortably
// under the new 64 MB cap) is parsed in full rather than truncated.
func TestParseTraktCSVAllowsRealisticLargeExport(t *testing.T) {
	var b strings.Builder
	b.WriteString("title,watched_at,tmdb,imdb,tvdb\n")
	const rows = 5000 // ~64 KB+ of CSV, well under 64 MB
	for i := 0; i < rows; i++ {
		b.WriteString("Example Movie,2024-03-04T05:06:07Z,12345,tt7654321,\n")
	}

	got, err := ParseTraktCSV(strings.NewReader(b.String()))
	if err != nil {
		t.Fatalf("ParseTraktCSV returned error: %v", err)
	}
	if len(got) != rows {
		t.Fatalf("got %d rows, want %d", len(got), rows)
	}
}
