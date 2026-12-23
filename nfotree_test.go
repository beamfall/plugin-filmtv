package filmtv

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestWalkNFOTreeSurfacesPathsAndArtwork asserts the migration walk yields one
// path-keyed item per video file and local artwork. Provider IDs are read by
// Parser during identification, not carried through the import source.
func TestWalkNFOTreeSurfacesPathsAndArtwork(t *testing.T) {
	root := t.TempDir()

	// Per-file sidecar + poster.
	write(t, filepath.Join(root, "A", "A.mkv"), "x")
	write(t, filepath.Join(root, "A", "A.nfo"), `<movie><title>A</title><year>2024</year><uniqueid type="tmdb">12345</uniqueid></movie>`)
	write(t, filepath.Join(root, "A", "poster.jpg"), "img")
	// Folder-level NFO is irrelevant to the migration walk.
	write(t, filepath.Join(root, "B", "video.mkv"), "y")
	write(t, filepath.Join(root, "B", "movie.nfo"), `<movie><title>B</title><uniqueid type="imdb">tt9999999</uniqueid></movie>`)
	// No sidecar at all → path-only item.
	write(t, filepath.Join(root, "C", "c.mkv"), "z")
	// A non-video file is ignored.
	write(t, filepath.Join(root, "C", "readme.txt"), "ignore")

	items, err := walkNFOTree(root)
	if err != nil {
		t.Fatalf("walkNFOTree: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("got %d items, want 3: %#v", len(items), items)
	}

	byBase := map[string]int{}
	for i, it := range items {
		byBase[filepath.Base(it.Path)] = i
	}

	a := items[byBase["A.mkv"]]
	if len(a.Artwork) == 0 {
		t.Fatalf("A artwork = %#v, want the poster candidate", a.Artwork)
	}
}

// TestParseNFOFileBoundsReadSize asserts an oversized NFO sidecar is read
// through the maxNFOFileBytes cap rather than fully into memory: the fixture
// exceeds the cap, so parseNFOFile sees a truncated document (cut mid-tag)
// and returns ok=false instead of allocating unbounded memory for a
// hostile/huge sidecar.
func TestParseNFOFileBoundsReadSize(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "big.nfo")

	padding := strings.Repeat("x", maxNFOFileBytes)
	write(t, path, `<movie><title>`+padding+`</title><uniqueid type="tmdb">12345</uniqueid></movie>`)

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat fixture: %v", err)
	}
	if info.Size() <= maxNFOFileBytes {
		t.Fatalf("fixture size = %d, want > %d", info.Size(), maxNFOFileBytes)
	}

	if _, ok := parseNFOFile(path); ok {
		t.Fatalf("parseNFOFile() ok = true, want false for an over-cap file (truncated mid-document)")
	}
}

func TestParseNFOFileRejectsOversizedSidecarWithCompletePrefix(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "metadata.nfo")
	prefix := "<" + nfoFilmRoot + "><title>Complete</title></" + nfoFilmRoot + ">"
	for _, size := range []int{maxNFOFileBytes, maxNFOFileBytes + 1} {
		write(t, path, prefix+strings.Repeat(" ", size-len(prefix)))
		hint, ok := parseNFOFile(path)
		if want := size == maxNFOFileBytes; ok != want || want && hint.Title != "Complete" {
			t.Errorf("parseNFOFile at %d bytes = %+v, %t; want ok = %t", size, hint, ok, want)
		}
	}
}

// TestWalkNFOTreeSkipsUnreadableNonRootFile asserts that a non-root file the
// walk cannot read (permission denied, a vanished entry, ...) is skipped —
// dropped from the result, not fatal to the rest of the walk — matching the
// same "one bad entry must not lose the rest of the library" posture as a
// corrupt NFO sidecar. Uses walkErrOverride (not chmod) so the failure is
// deterministic regardless of platform or whether the test runs as root.
func TestWalkNFOTreeSkipsUnreadableNonRootFile(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "A", "A.mkv"), "x")
	write(t, filepath.Join(root, "B", "bad.mkv"), "y")

	badPath := filepath.Join(root, "B", "bad.mkv")
	injected := errors.New("injected: permission denied")

	prev := walkErrOverride
	walkErrOverride = func(path string) error {
		if path == badPath {
			return injected
		}
		return nil
	}
	defer func() { walkErrOverride = prev }()

	items, err := walkNFOTree(root)
	if err != nil {
		t.Fatalf("walkNFOTree: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("got %d items, want 1 (bad.mkv skipped): %#v", len(items), items)
	}
	if filepath.Base(items[0].Path) != "A.mkv" {
		t.Fatalf("items[0] = %#v, want A.mkv", items[0])
	}
}

// TestWalkNFOTreeSkipsUnreadableNonRootDirectory asserts that a non-root
// directory the walk cannot open/read is skipped and traversal continues to
// its siblings, rather than aborting the whole walk. Uses walkErrOverride so
// the failure is deterministic instead of depending on platform-specific
// chmod behavior.
func TestWalkNFOTreeSkipsUnreadableNonRootDirectory(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "A", "A.mkv"), "x")
	badDir := filepath.Join(root, "bad")
	if err := os.MkdirAll(badDir, 0o755); err != nil {
		t.Fatal(err)
	}

	injected := errors.New("injected: permission denied")
	prev := walkErrOverride
	walkErrOverride = func(path string) error {
		if path == badDir {
			return injected
		}
		return nil
	}
	defer func() { walkErrOverride = prev }()

	items, err := walkNFOTree(root)
	if err != nil {
		t.Fatalf("walkNFOTree: %v", err)
	}
	if len(items) != 1 || filepath.Base(items[0].Path) != "A.mkv" {
		t.Fatalf("items = %#v, want just A.mkv", items)
	}
}

// TestWalkNFOTreeReturnsRootOpenFailure asserts that a root that cannot be
// opened/stat'd at all (here: doesn't exist) is still fatal — there is
// nothing to walk — unlike a non-root directory/file failure, which is
// skipped.
func TestWalkNFOTreeReturnsRootOpenFailure(t *testing.T) {
	root := filepath.Join(t.TempDir(), "does-not-exist")

	if _, err := walkNFOTree(root); err == nil {
		t.Fatal("walkNFOTree() err = nil, want non-nil for an unopenable root")
	}
}

func TestIdentificationFallsBackAfterNFOLimit(t *testing.T) {
	dir := t.TempDir()
	const stem = "Film {tmdb-123}"
	for _, body := range []string{
		strings.Repeat("<a>", 64) + strings.Repeat("</a>", 64),
		strings.Repeat("<a/>", 50_000),
	} {
		write(t, filepath.Join(dir, stem+".nfo"), `<movie><tmdbid>7</tmdbid>`+body+`</movie>`)
		ids, src := providerIDHints(filepath.Join(dir, stem+".mkv"))
		if src != "filename" || ids["tmdb"] != "123" {
			t.Errorf("over-limit sidecar: got %v from %s, want filename ID 123", ids, src)
		}
	}
}

func TestSidecarContainment(t *testing.T) {
	root := t.TempDir()
	show := filepath.Join(root, "Show")
	season := filepath.Join(show, "Season 01")
	media := filepath.Join(season, "Show.S01E01.mkv")
	writeNFO(t, media, "")
	outside := filepath.Join(root, "tvshow.nfo")
	writeNFO(t, outside, `<tvshow><tmdbid>7</tmdbid></tvshow>`)
	if ids, _ := providerIDHints(media); len(ids) != 0 {
		t.Fatalf("inherited unrelated ancestor: %v", ids)
	}
	if err := os.Symlink(outside, filepath.Join(show, "tvshow.nfo")); err != nil {
		t.Skip(err)
	}
	if err := os.Symlink("../../tvshow.nfo", filepath.Join(season, "Show.S01E01.nfo")); err != nil {
		t.Fatal(err)
	}
	if ids, _ := providerIDHints(media); len(ids) != 0 {
		t.Fatalf("followed escaping sidecar link: %v", ids)
	}
	if got := LocalNFOHydration(media); !got.Unreadable {
		t.Errorf("escaping sidecar hydration = %+v", got)
	}
	if _, err := NFOSignature(media); err == nil {
		t.Error("escaping sidecar supplied a signature")
	}
	if _, err := nfoWatchState(media); err == nil {
		t.Error("escaping sidecar supplied watch state")
	}
}

func TestNFOProviderIDsCollectUpwardAndSkipMovieNFOOnExtras(t *testing.T) {
	root := t.TempDir()
	showDir := filepath.Join(root, "Show")
	seasonDir := filepath.Join(showDir, "Season 01")
	if err := os.MkdirAll(seasonDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(showDir, "tvshow.nfo"), []byte(`<tvshow><uniqueid type="tmdb">9988</uniqueid></tvshow>`), 0o600); err != nil {
		t.Fatal(err)
	}
	epMedia := filepath.Join(seasonDir, "S01E01.mkv")
	if err := os.WriteFile(filepath.Join(seasonDir, "S01E01.nfo"), []byte(`<episodedetails><title>Pilot</title></episodedetails>`), 0o600); err != nil {
		t.Fatal(err)
	}
	hints, src := providerIDHints(epMedia)
	if src != "nfo" || hints["tmdb"] != "9988" {
		t.Errorf("episode with ID-less nfo got hints=%v src=%v, want tmdb=9988 from tvshow.nfo", hints, src)
	}

	movieDir := filepath.Join(root, "Film (2020)")
	if err := os.MkdirAll(movieDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(movieDir, "mo"+"vie.nfo"), []byte(`<movie><uniqueid type="tmdb">1122</uniqueid></movie>`), 0o600); err != nil {
		t.Fatal(err)
	}
	extraMedia := filepath.Join(movieDir, "Film-trailer.mkv")
	if extraHints, _ := providerIDHints(extraMedia); len(extraHints) != 0 {
		t.Errorf("extra inherited movie.nfo hints: %v", extraHints)
	}
}

func TestLinkedMediaFoldersKeepSidecars(t *testing.T) {
	store := t.TempDir()
	for name, body := range map[string]string{"Film/Film.nfo": "film", "Show/tvshow.nfo": "show"} {
		path := filepath.Join(store, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(store, "Show", "Season 1"), 0o700); err != nil {
		t.Fatal(err)
	}
	lib := t.TempDir()
	for _, name := range []string{"Film", "Show"} {
		if err := os.Symlink(filepath.Join(store, name), filepath.Join(lib, name)); err != nil {
			t.Skipf("symlink: %v", err)
		}
	}
	for _, media := range []string{"Film/Film.mkv", "Show/Season 1/Show.S01E01.mkv"} {
		if got := nfoSidecarsFor(filepath.Join(lib, media)); len(got) != 1 {
			t.Errorf("%s: sidecars = %v, want 1", media, got)
		}
	}
}
