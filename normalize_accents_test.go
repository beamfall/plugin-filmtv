package filmtv

import "testing"

// Accents fold for the scripts release names drop them in; marks that make a
// different letter stay (CORE-4050).
func TestNormalizeTitleKeepsKanaVoicing(t *testing.T) {
	for _, pair := range [][2]string{{"ガンダム", "カンタム"}, {"パン", "ハン"}} {
		if normalizeTitle(pair[0]) == normalizeTitle(pair[1]) {
			t.Errorf("%q and %q normalise alike", pair[0], pair[1])
		}
	}
	if got, want := normalizeTitle("JonBenét"), normalizeTitle("JonBenet"); got != want {
		t.Errorf("accent not folded: %q vs %q", got, want)
	}
}

// Letters Unicode does not decompose are spelled plainly, as release names
// write them.
func TestNormalizeTitleSpellsUndecomposedLatinLetters(t *testing.T) {
	for _, pair := range [][2]string{
		{"København", "Kobenhavn"}, {"Straße", "Strasse"}, {"Æon Flux", "Aeon Flux"},
		{"Sacré Cœur", "Sacre Coeur"}, {"Miłość", "Milosc"}, {"Þór", "Thor"},
	} {
		if got, want := normalizeTitle(pair[0]), normalizeTitle(pair[1]); got != want {
			t.Errorf("%q normalises to %q, %q to %q", pair[0], got, pair[1], want)
		}
	}
}
