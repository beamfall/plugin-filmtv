package filmtv

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	scrobble "github.com/beamfall/plugin-sdk/scrobble"
)

func videoEvent() scrobble.WatchedEvent {
	return scrobble.WatchedEvent{
		ProfileID:   "profile-1",
		MediaID:     "media-1",
		LibraryID:   "library-films",
		Class:       scrobble.ClassVideo,
		Title:       "Sintel",
		Year:        2010,
		ExternalIDs: []scrobble.ExternalID{{Scheme: SchemeTMDB, Value: "45745"}},
		WatchedAt:   time.Unix(1_700_000_000, 0).UTC(),
	}
}

// TestTraktAdapterPostsBearerHistory: the Trakt adapter posts to /sync/history
// with the Profile's token as a Bearer credential and the tmdb id in the body.
func TestTraktAdapterPostsBearerHistory(t *testing.T) {
	var gotAuth, gotPath, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	a := NewTraktAdapter(srv.Client(), srv.URL, "client-id-xyz")
	err := a.Submit(context.Background(), scrobble.Scrobble{
		Event:    videoEvent(),
		Identity: scrobble.ExternalID{Scheme: SchemeTMDB, Value: "45745"},
		Secret:   "token-abc",
	})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if gotAuth != "Bearer token-abc" {
		t.Errorf("Authorization header = %q, want Bearer token-abc", gotAuth)
	}
	if gotPath != "/sync/history" {
		t.Errorf("path = %q, want /sync/history", gotPath)
	}
	if !strings.Contains(gotBody, "45745") {
		t.Errorf("body missing tmdb id: %s", gotBody)
	}
}

// TestTraktAdapterNon2xxRetryable: a non-2xx response is an error so the
// dispatcher retries it.
func TestTraktAdapterNon2xxRetryable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	a := NewTraktAdapter(srv.Client(), srv.URL, "cid")
	if err := a.Submit(context.Background(), scrobble.Scrobble{Identity: scrobble.ExternalID{Scheme: SchemeTMDB, Value: "1"}}); err == nil {
		t.Fatal("a 500 response must be an error (retryable)")
	}
}

func TestTraktAdapterDeclaredEndpointsUsesBaseURLOrigin(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()

	a := NewTraktAdapter(srv.Client(), srv.URL+"/nested", "cid")
	got := a.DeclaredEndpoints()
	if len(got) != 1 || got[0] != srv.URL {
		t.Fatalf("DeclaredEndpoints() = %#v, want %#v", got, []string{srv.URL})
	}
}

func TestTraktAdapterDeclaredEndpointsDefaultsToTrakt(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()

	a := NewTraktAdapter(srv.Client(), "", "cid")
	got := a.DeclaredEndpoints()
	if len(got) != 1 || got[0] != defaultTraktBaseURL {
		t.Fatalf("DeclaredEndpoints() = %#v, want %#v", got, []string{defaultTraktBaseURL})
	}
}

func TestNewTraktAdapterPanicsOnNilClient(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("NewTraktAdapter(nil, ...) did not panic")
		}
	}()
	NewTraktAdapter(nil, "", "cid")
}

// stubSecretSource resolves any ref to a fixed secret; sufficient for factory
// tests that only exercise BaseURL validation.
type stubSecretSource struct{ secret string }

func (s stubSecretSource) Secret(string) (string, error) { return s.secret, nil }

// TestTraktScrobbleFactoryValidatesBaseURL: the factory validates the
// configured/default origin at load time — absolute http(s), non-empty host,
// no embedded userinfo — and preserves httptest injection for a valid URL.
func TestTraktScrobbleFactoryValidatesBaseURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()

	cases := []struct {
		name    string
		baseURL string
		wantErr bool
	}{
		{"valid httptest url preserved", srv.URL, false},
		{"empty defaults to production", "", false},
		{"missing scheme rejected", "api.trakt.tv", true},
		{"non-http(s) scheme rejected", "ftp://api.trakt.tv", true},
		{"empty host rejected", "https:///sync", true},
		{"userinfo rejected", "https://user:pass@api.trakt.tv", true},
		{"malformed url rejected", "https://api.trakt.tv/%zz", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := scrobble.AdapterConfig{BaseURL: tc.baseURL, ClientIDRef: "ref"}
			_, err := TraktScrobbleFactory(srv.Client(), cfg, stubSecretSource{secret: "cid"})
			if tc.wantErr && err == nil {
				t.Fatalf("TraktScrobbleFactory(%q): want error, got nil", tc.baseURL)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("TraktScrobbleFactory(%q): unexpected error: %v", tc.baseURL, err)
			}
		})
	}
}

// TestTraktScrobbleFactoryErrorNeverEchoesRawURL: the validation error is a
// fixed, bounded message that never leaks the raw (possibly credential- or
// query-bearing) input URL back to the caller.
func TestTraktScrobbleFactoryErrorNeverEchoesRawURL(t *testing.T) {
	const raw = "https://user:s3cr3t-pass@api.trakt.tv/?token=leak-me"
	cfg := scrobble.AdapterConfig{BaseURL: raw, ClientIDRef: "ref"}
	_, err := TraktScrobbleFactory(http.DefaultClient, cfg, stubSecretSource{secret: "cid"})
	if err == nil {
		t.Fatal("want error for userinfo-bearing base url, got nil")
	}
	if strings.Contains(err.Error(), "s3cr3t-pass") || strings.Contains(err.Error(), "leak-me") {
		t.Fatalf("error echoes credential/query material: %v", err)
	}
}

// TestTraktScrobbleFactorySubmitsThroughValidatedBaseURL: a factory-created
// adapter's DeclaredEndpoints reports the origin of the validated base URL,
// and Submit through that adapter actually reaches that origin — proving the
// validated URL, not some other value, is what the adapter uses end-to-end.
func TestTraktScrobbleFactorySubmitsThroughValidatedBaseURL(t *testing.T) {
	var gotPath, gotHost string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotHost = r.Host
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	cfg := scrobble.AdapterConfig{BaseURL: srv.URL, ClientIDRef: "ref"}
	adapter, err := TraktScrobbleFactory(srv.Client(), cfg, stubSecretSource{secret: "cid"})
	if err != nil {
		t.Fatalf("TraktScrobbleFactory: unexpected error: %v", err)
	}

	endpoints := adapter.DeclaredEndpoints()
	if len(endpoints) != 1 || endpoints[0] != srv.URL {
		t.Fatalf("DeclaredEndpoints() = %#v, want %#v", endpoints, []string{srv.URL})
	}

	err = adapter.Submit(context.Background(), scrobble.Scrobble{
		Event:    videoEvent(),
		Identity: scrobble.ExternalID{Scheme: SchemeTMDB, Value: "45745"},
		Secret:   "token-abc",
	})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if gotPath != "/sync/history" {
		t.Errorf("path = %q, want /sync/history", gotPath)
	}
	wantHost := strings.TrimPrefix(strings.TrimPrefix(srv.URL, "https://"), "http://")
	if gotHost != wantHost {
		t.Errorf("host = %q, want %q", gotHost, wantHost)
	}
}

// TestTraktAdapterPostsEpisodesUnderEpisodesKey: an indexed target is sent as a
// Trakt episode (not a movie), against a fake Trakt server.
func TestTraktAdapterPostsEpisodesUnderEpisodesKey(t *testing.T) {
	cases := []struct {
		hint    scrobble.TargetHint
		wantKey string
	}{
		{scrobble.TargetIndexed, "episodes"},
		{scrobble.TargetStandalone, "movies"},
	}
	for _, tc := range cases {
		var got map[string][]map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
				t.Errorf("decode: %v", err)
			}
			w.WriteHeader(http.StatusCreated)
		}))
		ev := videoEvent()
		ev.TargetHint = tc.hint
		a := NewTraktAdapter(srv.Client(), srv.URL, "cid")
		err := a.Submit(context.Background(), scrobble.Scrobble{
			Event:    ev,
			Identity: scrobble.ExternalID{Scheme: SchemeTVDB, Value: "4458"},
			Secret:   "tok",
		})
		srv.Close()
		if err != nil {
			t.Fatalf("%s: Submit: %v", tc.hint, err)
		}
		if len(got) != 1 || len(got[tc.wantKey]) != 1 {
			t.Fatalf("%s: body keys = %v, want only %q", tc.hint, got, tc.wantKey)
		}
		ids, _ := got[tc.wantKey][0]["ids"].(map[string]any)
		if ids["tvdb"] != float64(4458) {
			t.Errorf("%s: ids = %v, want tvdb 4458", tc.hint, ids)
		}
	}
}

type doerFunc func(*http.Request) (*http.Response, error)

func (f doerFunc) Do(r *http.Request) (*http.Response, error) { return f(r) }

func TestTraktAdapterP1Hardening(t *testing.T) {
	t.Run("redirect is not followed", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/sync/history" {
				t.Error("unexpected redirected request")
				return
			}
			http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
		}))
		defer srv.Close()
		client := srv.Client()
		a := NewTraktAdapter(client, srv.URL, "cid")
		err := a.Submit(context.Background(), scrobble.Scrobble{
			Identity: scrobble.ExternalID{Scheme: SchemeTMDB, Value: "42"}, Secret: "tok",
		})
		if err == nil || client.CheckRedirect != nil {
			t.Fatal("expected redirect error and unchanged caller client")
		}
	})
	t.Run("rejects non-numeric and unsupported ids", func(t *testing.T) {
		a := NewTraktAdapter(doerFunc(func(*http.Request) (*http.Response, error) {
			t.Fatal("unexpected HTTP call for invalid identity")
			return nil, nil
		}), "https://api.trakt.tv", "cid")
		for _, id := range []scrobble.ExternalID{
			{Scheme: SchemeTMDB, Value: "abc"},
			{Scheme: SchemeTMDB, Value: "0"},
			{Scheme: SchemeTVDB, Value: "-5"},
			{Scheme: "anilist", Value: "123"},
			{Scheme: SchemeIMDB, Value: ""},
		} {
			if err := a.Submit(context.Background(), scrobble.Scrobble{Identity: id, Secret: "tok"}); err == nil {
				t.Errorf("Submit(%+v) = nil, want error", id)
			}
		}
	})

	t.Run("sets User-Agent and parses 2xx not_found", func(t *testing.T) {
		var gotUA string
		a := NewTraktAdapter(doerFunc(func(r *http.Request) (*http.Response, error) {
			gotUA = r.Header.Get("User-Agent")
			return &http.Response{
				StatusCode: http.StatusCreated,
				Body:       io.NopCloser(strings.NewReader(`{"added":{"movies":0},"not_found":{"movies":[{"ids":{"tmdb":42}}]}}`)),
			}, nil
		}), "https://api.trakt.tv", "cid")
		err := a.Submit(context.Background(), scrobble.Scrobble{
			Identity: scrobble.ExternalID{Scheme: SchemeTMDB, Value: "42"},
			Secret:   "tok",
		})
		if !errors.Is(err, ErrTraktNotFound) {
			t.Fatalf("Submit 2xx not_found err = %v, want ErrTraktNotFound", err)
		}
		if gotUA == "" {
			t.Error("User-Agent header was empty")
		}
	})

	t.Run("classifies 429 401 404 5xx", func(t *testing.T) {
		cases := []struct {
			status  int
			headers http.Header
			wantErr error
		}{
			{http.StatusTooManyRequests, http.Header{"Retry-After": []string{"15"}}, ErrTraktRateLimited},
			{http.StatusUnauthorized, nil, ErrTraktUnauthorized},
			{http.StatusNotFound, nil, ErrTraktNotFound},
			{http.StatusBadGateway, nil, ErrTraktServer},
		}
		for _, tc := range cases {
			a := NewTraktAdapter(doerFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.status, Header: tc.headers, Body: http.NoBody}, nil
			}), "https://api.trakt.tv", "cid")
			err := a.Submit(context.Background(), scrobble.Scrobble{
				Identity: scrobble.ExternalID{Scheme: SchemeTMDB, Value: "42"},
				Secret:   "tok",
			})
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("status %d err = %v, want %v", tc.status, err, tc.wantErr)
			}
			if tc.status == http.StatusTooManyRequests {
				var rl *TraktRateLimitedError
				if !errors.As(err, &rl) || rl.RetryAfter != 15*time.Second {
					t.Errorf("429 RetryAfter = %+v, want 15s", rl)
				}
			}
		}
	})

	t.Run("factory requires HTTPS off-loopback and guards nil secrets or empty clientID", func(t *testing.T) {
		client := doerFunc(func(*http.Request) (*http.Response, error) { return nil, nil })
		if _, err := TraktScrobbleFactory(client, scrobble.AdapterConfig{BaseURL: "http://api.trakt.tv", ClientIDRef: "ref"}, stubSecretSource{secret: "cid"}); err == nil {
			t.Error("expected error for off-loopback http://")
		}
		if _, err := TraktScrobbleFactory(client, scrobble.AdapterConfig{BaseURL: "http://127.0.0.1:8080", ClientIDRef: "ref"}, stubSecretSource{secret: "cid"}); err != nil {
			t.Errorf("loopback http://127.0.0.1 unexpected error: %v", err)
		}
		if _, err := TraktScrobbleFactory(client, scrobble.AdapterConfig{ClientIDRef: "ref"}, nil); err == nil {
			t.Error("expected error for nil secret source")
		}
		if _, err := TraktScrobbleFactory(client, scrobble.AdapterConfig{ClientIDRef: "ref"}, stubSecretSource{secret: "  "}); err == nil {
			t.Error("expected error for empty clientID")
		}
	})
}
