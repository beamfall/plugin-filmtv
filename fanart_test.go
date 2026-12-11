package filmtv_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	sdk "github.com/beamfall/plugin-sdk"
	"github.com/beamfall/plugin-sdk/sdktest"

	filmtv "github.com/beamfall/plugin-filmtv"
)

// TestFanartScrapersAreOptionalAndAfterTMDB pins the binding fanart.tv terms
// (CORE-0397): optional operator-supplied project key plus optional personal
// client_key, visible attribution, per-item lookup only (no catalog sweep or
// children), request spacing, and scraper slice order after TMDB and TheTVDB.
func TestFanartScrapersAreOptionalAndAfterTMDB(t *testing.T) {
	b := filmtv.Bundle()

	index := map[string]int{}
	for i, s := range b.Scrapers {
		index[s.ID] = i
	}

	for _, id := range []string{"fanart-movie", "fanart-tv"} {
		scraper := scraperByID(t, id)
		if scraper.AuthRef != "fanart-api-key" {
			t.Errorf("%s AuthRef = %q, want fanart-api-key", id, scraper.AuthRef)
		}
		if !scraper.OptionalAuth {
			t.Errorf("%s OptionalAuth = false, want true", id)
		}
		if scraper.AuthStyle != "query:api_key" {
			t.Errorf("%s AuthStyle = %q, want query:api_key", id, scraper.AuthStyle)
		}
		if scraper.Endpoint != "https://webservice.fanart.tv/v3" {
			t.Errorf("%s Endpoint = %q, want https://webservice.fanart.tv/v3", id, scraper.Endpoint)
		}
		if scraper.Attribution == nil {
			t.Errorf("%s declares no attribution", id)
		} else {
			if scraper.Attribution.URL != "https://fanart.tv" {
				t.Errorf("%s Attribution.URL = %q, want https://fanart.tv", id, scraper.Attribution.URL)
			}
			if scraper.Attribution.Text.Resolve("") == "" {
				t.Errorf("%s Attribution.Text is empty", id)
			}
		}
		if scraper.CredentialHelp == nil {
			t.Errorf("%s declares no CredentialHelp", id)
		}
		if scraper.SearchTemplate != "" {
			t.Errorf("%s SearchTemplate = %q, want empty (no catalog browsing)", id, scraper.SearchTemplate)
		}
		if len(scraper.Children) != 0 {
			t.Errorf("%s Children = %d, want 0 (no catalog browsing)", id, len(scraper.Children))
		}
		if scraper.MinRequestIntervalMS <= 0 {
			t.Errorf("%s MinRequestIntervalMS = %d, want > 0", id, scraper.MinRequestIntervalMS)
		}
	}

	if index["fanart-movie"] <= index["tmdb-movie"] {
		t.Errorf("fanart-movie index %d must be after tmdb-movie index %d", index["fanart-movie"], index["tmdb-movie"])
	}
	if index["fanart-tv"] <= index["tmdb-tv"] {
		t.Errorf("fanart-tv index %d must be after tmdb-tv index %d", index["fanart-tv"], index["tmdb-tv"])
	}
	if index["fanart-tv"] <= index["tvdb-series"] {
		t.Errorf("fanart-tv index %d must be after tvdb-series index %d", index["fanart-tv"], index["tvdb-series"])
	}

	var clientKey *sdk.ConfigFieldSpec
	for i := range b.ConfigFields {
		if b.ConfigFields[i].Name == "fanart-client-key" {
			clientKey = &b.ConfigFields[i]
			break
		}
	}
	if clientKey == nil {
		t.Fatal("ConfigFields is missing fanart-client-key")
	}
	if clientKey.Required {
		t.Error("fanart-client-key Required = true, want false")
	}
	if clientKey.Default != "" {
		t.Errorf("fanart-client-key Default = %q, want empty", clientKey.Default)
	}
	if !slices.Contains(clientKey.Scopes, "profile") {
		t.Errorf("fanart-client-key Scopes = %v, want to include profile", clientKey.Scopes)
	}
}

// TestFanartNeverEmbedsAKey verifies that no API key is embedded anywhere in
// the serialized bundle and that fanart templates carry only the
// {config.fanart-client-key} placeholder after client_key=.
func TestFanartNeverEmbedsAKey(t *testing.T) {
	raw, err := json.Marshal(filmtv.Bundle())
	if err != nil {
		t.Fatalf("json.Marshal(Bundle()): %v", err)
	}
	encoded := string(raw)
	if strings.Contains(encoded, "api_key=") {
		t.Error("serialized bundle contains literal api_key=")
	}
	stripped := strings.ReplaceAll(encoded, "query:api_key", "")
	if strings.Contains(stripped, "api_key") {
		t.Error("serialized bundle mentions api_key outside AuthStyle query:api_key")
	}

	for _, id := range []string{"fanart-movie", "fanart-tv"} {
		scraper := scraperByID(t, id)
		templates := []string{scraper.LookupTemplate}
		for _, tmpl := range scraper.LookupByIDTemplate {
			templates = append(templates, tmpl)
		}
		for _, tmpl := range templates {
			_, after, ok := strings.Cut(tmpl, "client_key=")
			if !ok {
				t.Errorf("%s template %q missing client_key= query parameter", id, tmpl)
				continue
			}
			val, _, _ := strings.Cut(after, "&")
			if val != "{config.fanart-client-key}" {
				t.Errorf("%s template %q has client_key=%q, want {config.fanart-client-key}", id, tmpl, val)
			}
		}
	}
}

// TestFanartScraperTraces grades the fanart.tv movie and TV scrapers against
// recorded synthetic fixtures via the SDK's offline reference trace runner.
func TestFanartScraperTraces(t *testing.T) {
	queryAuth := sdktest.AuthPlacement{Location: "query", Name: "api_key", InURL: true}
	sdktest.RunScraperTraceConformance(t, []sdktest.ScraperTraceVector{
		{
			Name: "fanart-movie lookup",
			Spec: scraperByID(t, "fanart-movie"),
			Input: sdktest.TraceInput{
				ID:        "603",
				LookupDoc: loadFixture(t, "fanart-movie.json"),
			},
			Want: sdktest.ScraperTrace{
				Requests: []sdktest.TraceRequest{{
					Role:   "lookup",
					Method: "GET",
					URL:    "https://webservice.fanart.tv/v3/movies/603?client_key={config.fanart-client-key}",
					Auth:   queryAuth,
				}},
				Artwork: map[string]string{
					"poster":   "https://assets.fanart.tv/fanart/movies/603/movieposter/example-1.png",
					"backdrop": "https://assets.fanart.tv/fanart/movies/603/moviebackground/example-1.png",
					"logo":     "https://assets.fanart.tv/fanart/movies/603/hdmovielogo/example-1.png",
					"clearart": "https://assets.fanart.tv/fanart/movies/603/hdmovieclearart/example-1.png",
					"banner":   "https://assets.fanart.tv/fanart/movies/603/moviebanner/example-1.png",
					"disc":     "https://assets.fanart.tv/fanart/movies/603/moviedisc/example-1.png",
				},
			},
		},
		{
			Name: "fanart-tv lookup",
			Spec: scraperByID(t, "fanart-tv"),
			Input: sdktest.TraceInput{
				ID:        "70001",
				LookupDoc: loadFixture(t, "fanart-tv.json"),
			},
			Want: sdktest.ScraperTrace{
				Requests: []sdktest.TraceRequest{{
					Role:   "lookup",
					Method: "GET",
					URL:    "https://webservice.fanart.tv/v3/tv/70001?client_key={config.fanart-client-key}",
					Auth:   queryAuth,
				}},
				Artwork: map[string]string{
					"poster":   "https://assets.fanart.tv/fanart/tv/70001/tvposter/example-1.png",
					"backdrop": "https://assets.fanart.tv/fanart/tv/70001/showbackground/example-1.png",
					"logo":     "https://assets.fanart.tv/fanart/tv/70001/hdtvlogo/example-1.png",
					"clearart": "https://assets.fanart.tv/fanart/tv/70001/hdclearart/example-1.png",
					"banner":   "https://assets.fanart.tv/fanart/tv/70001/tvbanner/example-1.png",
				},
			},
		},
	})
}

// TestFanartSlotsAreInVocabulary checks that every artwork slot declared by
// the fanart.tv scrapers is part of the SDK's fixed artwork slot vocabulary.
func TestFanartSlotsAreInVocabulary(t *testing.T) {
	vocab := sdk.ArtworkSlots()
	for _, id := range []string{"fanart-movie", "fanart-tv"} {
		scraper := scraperByID(t, id)
		if len(scraper.ArtworkMap) == 0 {
			t.Errorf("%s ArtworkMap is empty", id)
		}
		for slot := range scraper.ArtworkMap {
			if !slices.Contains(vocab, slot) {
				t.Errorf("%s ArtworkMap slot %q is not in sdk.ArtworkSlots() (%v)", id, slot, vocab)
			}
		}
	}
}
