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
