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
		if scraper.ClientAuth == nil {
			t.Errorf("%s declares no ClientAuth", id)
		} else {
			if scraper.ClientAuth.AuthRef != "fanart-client-key" {
				t.Errorf("%s ClientAuth.AuthRef = %q, want fanart-client-key", id, scraper.ClientAuth.AuthRef)
			}
			if scraper.ClientAuth.AuthStyle != "query:client_key" {
				t.Errorf("%s ClientAuth.AuthStyle = %q, want query:client_key", id, scraper.ClientAuth.AuthStyle)
			}
			if scraper.ClientAuth.CredentialHelp == nil {
				t.Errorf("%s ClientAuth declares no CredentialHelp", id)
			}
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

	for _, f := range b.ConfigFields {
		if f.Name == "fanart-client-key" {
			t.Errorf("ConfigFields must not contain plaintext %q", f.Name)
		}
	}

	for _, ltID := range []string{"films", "tvshows"} {
		lt, ok := sdk.LibraryTypeByID(b, ltID)
		if !ok {
			t.Fatalf("LibraryTypeByID(%q): not found", ltID)
		}
		var field *sdk.LibrarySetupField
		for i := range lt.Setup.Fields {
			if lt.Setup.Fields[i].Credential != nil && lt.Setup.Fields[i].Credential.Ref == "fanart-client-key" {
				field = &lt.Setup.Fields[i]
				break
			}
		}
		if field == nil {
			t.Fatalf("library type %q missing setup credential field with Ref fanart-client-key", ltID)
		}
		if field.Type != sdk.SetupFieldSecret || !field.Secret || !field.IsSecret() {
			t.Errorf("%s/fanart-client-key: want Secret field, got type=%q secret=%v", ltID, field.Type, field.Secret)
		}
		if !field.Advanced {
			t.Errorf("%s/fanart-client-key: Advanced = false, want true", ltID)
		}
		if field.Required {
			t.Errorf("%s/fanart-client-key: Required = true, want false", ltID)
		}
		if field.Credential.EffectiveScope() != sdk.CredentialScopeServer {
			t.Errorf("%s/fanart-client-key: EffectiveScope() = %q, want %q", ltID, field.Credential.EffectiveScope(), sdk.CredentialScopeServer)
		}
	}
}

// TestFanartNeverEmbedsAKey verifies that no API key is embedded anywhere in
// the serialized bundle and that fanart templates do not carry client_key
// (the optional personal key rides ClientAuth).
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
	if strings.Contains(encoded, "client_key=") {
		t.Error("serialized bundle contains literal client_key=")
	}
	strippedClient := strings.ReplaceAll(encoded, "query:client_key", "")
	if strings.Contains(strippedClient, "client_key") {
		t.Error("serialized bundle mentions client_key outside ClientAuth AuthStyle query:client_key")
	}

	for _, id := range []string{"fanart-movie", "fanart-tv"} {
		scraper := scraperByID(t, id)
		templates := []string{scraper.LookupTemplate}
		for _, tmpl := range scraper.LookupByIDTemplate {
			templates = append(templates, tmpl)
		}
		for _, tmpl := range templates {
			if strings.Contains(tmpl, "client_key") {
				t.Errorf("%s template %q contains client_key; personal key must ride ClientAuth", id, tmpl)
			}
		}
	}
}

// TestFanartScraperTraces grades the fanart.tv movie and TV scrapers against
// recorded synthetic fixtures via the SDK's offline reference trace runner.
func TestFanartScraperTraces(t *testing.T) {
	queryAuth := sdktest.AuthPlacement{Location: "query", Name: "api_key", InURL: true}
	clientAuth := sdktest.AuthPlacement{Location: "query", Name: "client_key", InURL: true}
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
					Role:       "lookup",
					Method:     "GET",
					URL:        "https://webservice.fanart.tv/v3/movies/603",
					Auth:       queryAuth,
					ClientAuth: clientAuth,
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
					Role:       "lookup",
					Method:     "GET",
					URL:        "https://webservice.fanart.tv/v3/tv/70001",
					Auth:       queryAuth,
					ClientAuth: clientAuth,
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
