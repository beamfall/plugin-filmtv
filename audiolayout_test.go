package filmtv_test

import (
	"testing"

	filmtv "github.com/beamfall/plugin-filmtv"
	sdk "github.com/beamfall/plugin-sdk"
)

// CORE-2761: an audio channel layout count ("AC3 5.1x2+2.0x3") is no NxM
// season code, while the same digits after a title numeral still are.
func TestAudioLayoutCountIsNotASeasonCode(t *testing.T) {
	parser := filmtv.New()
	films := []string{
		"Escaflowne (2000) (BDRip x265 AC3 5.1x2+2.0x3).mkv",
		"Escaflowne (2000) (BDRip x265 AC3 5.1x2 + 2.0x3).mkv",
		"Escaflowne (2000) (BDRip x265 DTS-HD MA 5.1x2).mkv",
	}
	for _, path := range films {
		got, _ := parser.Parse(path, sdk.ParseProbe{})
		if got.Class != "movie" || got.Title != "Escaflowne" || got.Year != 2000 {
			t.Errorf("%q = %+v, want the film Escaflowne (2000)", path, got)
		}
	}
	episodes := []struct {
		path        string
		wantEpisode int
	}{
		{"Babylon.5.1x02.Soul.Hunter.mkv", 2},
		{"Stargate.SG-1.1x02.Children.of.the.Gods.mkv", 2},
		{"Doctor.Who.2005.8x11.Dark.Water.720p.mkv", 11},
		{"Doctor.Who.2005.8x11+Extras.mkv", 11},
	}
	for _, c := range episodes {
		got, _ := parser.Parse(c.path, sdk.ParseProbe{})
		if got.Class != "episode" || got.Index != c.wantEpisode {
			t.Errorf("%q = %+v, want an episode with index %d", c.path, got, c.wantEpisode)
		}
	}
}
