package filmtv

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	scrobble "github.com/beamfall/plugin-sdk/scrobble"
)

const (
	ScrobbleServiceTrakt scrobble.Service = "trakt"
	SchemeTMDB           string           = "tmdb"
	SchemeIMDB           string           = "imdb"
	SchemeTVDB           string           = "tvdb"

	defaultTraktBaseURL = "https://api.trakt.tv"
	traktUserAgent      = "Beamfall-FilmTV/0.1.4"
	traktBodyLimit      = 1 << 16
)

var (
	ErrTraktRateLimited  = errors.New("scrobble trakt: rate limited")
	ErrTraktUnauthorized = errors.New("scrobble trakt: unauthorized")
	ErrTraktNotFound     = errors.New("scrobble trakt: not found")
	ErrTraktServer       = errors.New("scrobble trakt: server error")
)

// TraktRateLimitedError is returned on HTTP 429 from Trakt, carrying the parsed
// Retry-After delay when present.
type TraktRateLimitedError struct {
	RetryAfter time.Duration
}

func (e *TraktRateLimitedError) Error() string {
	if e.RetryAfter > 0 {
		return fmt.Sprintf("scrobble %s: endpoint returned status %d, retry after %s", ScrobbleServiceTrakt, http.StatusTooManyRequests, e.RetryAfter)
	}
	return fmt.Sprintf("scrobble %s: endpoint returned status %d", ScrobbleServiceTrakt, http.StatusTooManyRequests)
}

func (e *TraktRateLimitedError) Unwrap() error { return ErrTraktRateLimited }

// drainClose reads and closes a response body so the connection can be reused,
// bounding the read so a hostile/huge error body cannot exhaust memory.
func drainClose(resp *http.Response) {
	if resp == nil || resp.Body == nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	_ = resp.Body.Close()
}

// TraktAdapter pushes a watched check-in to Trakt's sync/history endpoint.
// It consumes the video External IDs the Film & TV plugin
// writes (TMDB preferred, then IMDB, then TVDB). The Profile's OAuth access
// token (from the 0600 secure store, resolved by the dispatcher) authorizes the
// request as a Bearer token; ClientID is the operator-registered Trakt API app
// id (a public client identifier, not a per-Profile secret).
type TraktAdapter struct {
	client   scrobble.Doer
	baseURL  string
	clientID string
}

// NewTraktAdapter builds the Trakt adapter. baseURL defaults to the production
// API host; tests point it at an httptest server. clientID is the operator's
// registered Trakt application id.
func NewTraktAdapter(client scrobble.Doer, baseURL, clientID string) *TraktAdapter {
	if client == nil {
		panic("scrobble trakt adapter: nil client")
	}
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultTraktBaseURL
	}
	// Do not forward the API key or OAuth token to a redirect target.
	// Custom Doers own their redirect policy.
	if c, ok := client.(*http.Client); ok {
		local := *c
		local.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		client = &local
	}
	return &TraktAdapter{client: client, baseURL: strings.TrimRight(baseURL, "/"), clientID: clientID}
}

func (a *TraktAdapter) Service() scrobble.Service  { return ScrobbleServiceTrakt }
func (a *TraktAdapter) Class() scrobble.MediaClass { return scrobble.ClassVideo }
func (a *TraktAdapter) IdentitySchemes() []string {
	return []string{SchemeTMDB, SchemeIMDB, SchemeTVDB}
}
func (a *TraktAdapter) DeclaredEndpoints() []string {
	u, err := url.Parse(a.baseURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil
	}
	return []string{u.Scheme + "://" + u.Host}
}

// Submit posts the watched item to Trakt's sync/history endpoint. The id is sent
// under the namespace matching the resolved scheme (Trakt's "ids" object keys:
// tmdb/imdb/tvdb). The submission posts the item under Trakt's top-level item
// array (the literal API key below is Trakt's wire vocabulary, not Core's);
// finer-grained per-segment check-ins are a later refinement — the dispatcher
// fires once on the watched transition, so a single history POST is the correct
// minimal submission. An indexed target hint posts as a Trakt episode.
func (a *TraktAdapter) Submit(ctx context.Context, s scrobble.Scrobble) error {
	if err := validateTraktBaseURL(a.baseURL); err != nil {
		return err
	}
	if strings.TrimSpace(a.clientID) == "" {
		return fmt.Errorf("scrobble %s: empty client ID", ScrobbleServiceTrakt)
	}
	val := strings.TrimSpace(s.Identity.Value)
	if val == "" {
		return fmt.Errorf("scrobble %s: empty identity value for scheme %q", ScrobbleServiceTrakt, s.Identity.Scheme)
	}
	ids := map[string]any{}
	switch s.Identity.Scheme {
	case SchemeIMDB:
		ids["imdb"] = val
	case SchemeTVDB:
		n, err := strconv.Atoi(val)
		if err != nil || n <= 0 {
			return fmt.Errorf("scrobble %s: invalid %s id %q", ScrobbleServiceTrakt, SchemeTVDB, val)
		}
		ids["tvdb"] = n
	case SchemeTMDB:
		n, err := strconv.Atoi(val)
		if err != nil || n <= 0 {
			return fmt.Errorf("scrobble %s: invalid %s id %q", ScrobbleServiceTrakt, SchemeTMDB, val)
		}
		ids["tmdb"] = n
	default:
		return fmt.Errorf("scrobble %s: unsupported identity scheme %q", ScrobbleServiceTrakt, s.Identity.Scheme)
	}
	item := map[string]any{"ids": ids}
	if !s.Event.WatchedAt.IsZero() {
		item["watched_at"] = s.Event.WatchedAt.UTC().Format("2006-01-02T15:04:05.000Z")
	}
	// Items with an indexed target (one episode within a parent sequence) go
	// under Trakt's "episodes" key, keyed by the episode's own ids; every
	// other item is a standalone "movies" entry.
	key := "movies"
	if s.Event.TargetHint == scrobble.TargetIndexed {
		key = "episodes"
	}
	body, err := json.Marshal(map[string]any{key: []any{item}})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/sync/history", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", traktUserAgent)
	req.Header.Set("trakt-api-version", "2")
	req.Header.Set("trakt-api-key", a.clientID)
	req.Header.Set("Authorization", "Bearer "+s.Secret)
	resp, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer drainClose(resp)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return traktStatusError(resp)
	}
	return traktEnvelopeError(resp)
}

func traktStatusError(resp *http.Response) error {
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return &TraktRateLimitedError{RetryAfter: traktRetryAfter(resp.Header, time.Now())}
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("%w: status %d", ErrTraktUnauthorized, resp.StatusCode)
	case resp.StatusCode == http.StatusNotFound:
		return fmt.Errorf("%w: status %d", ErrTraktNotFound, resp.StatusCode)
	case resp.StatusCode >= 500 && resp.StatusCode <= 599:
		return fmt.Errorf("%w: status %d", ErrTraktServer, resp.StatusCode)
	default:
		return fmt.Errorf("scrobble %s: endpoint returned status %d", ScrobbleServiceTrakt, resp.StatusCode)
	}
}

func traktRetryAfter(h http.Header, now time.Time) time.Duration {
	v := strings.TrimSpace(h.Get("Retry-After"))
	if v == "" {
		return 0
	}
	if secs, err := strconv.ParseInt(v, 10, 64); err == nil {
		if secs < 0 {
			return 0
		}
		if secs > math.MaxInt64/int64(time.Second) {
			return time.Duration(math.MaxInt64)
		}
		return time.Duration(secs) * time.Second
	}
	if when, err := http.ParseTime(v); err == nil {
		if d := when.Sub(now); d > 0 {
			return d
		}
	}
	return 0
}

type traktSyncResponse struct {
	NotFound struct {
		Movies   []json.RawMessage `json:"movies"`
		Shows    []json.RawMessage `json:"shows"`
		Seasons  []json.RawMessage `json:"seasons"`
		Episodes []json.RawMessage `json:"episodes"`
	} `json:"not_found"`
}

func traktEnvelopeError(resp *http.Response) error {
	if resp.Body == nil {
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, traktBodyLimit+1))
	if err != nil {
		return fmt.Errorf("scrobble %s: could not read response body", ScrobbleServiceTrakt)
	}
	if len(body) > traktBodyLimit {
		return fmt.Errorf("scrobble %s: response body exceeded %d bytes", ScrobbleServiceTrakt, traktBodyLimit)
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	var parsed traktSyncResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return fmt.Errorf("scrobble %s: malformed response body", ScrobbleServiceTrakt)
	}
	nf := parsed.NotFound
	if len(nf.Movies) > 0 || len(nf.Shows) > 0 || len(nf.Seasons) > 0 || len(nf.Episodes) > 0 {
		return fmt.Errorf("%w: item reported in not_found", ErrTraktNotFound)
	}
	return nil
}

// errTraktBaseURLInvalid is returned when the configured/default Trakt base
// URL fails validation. The message is fixed and never echoes the raw input,
// which could carry embedded credentials or query material an operator
// pasted into the config.
var errTraktBaseURLInvalid = errors.New("scrobble trakt adapter: base url must be an absolute https url (or http on loopback) with a host and no embedded credentials")

func isTraktLoopbackHost(host string) bool {
	ip, err := netip.ParseAddr(host)
	return strings.EqualFold(host, "localhost") || (err == nil && ip.IsLoopback())
}

// validateTraktBaseURL parses and validates the configured/default Trakt API
// origin at factory load: it must be an absolute https URL (or http only for
// loopback hosts) with a non-empty host and no userinfo (embedded credentials).
func validateTraktBaseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return errTraktBaseURLInvalid
	}
	if u.Hostname() == "" || u.User != nil {
		return errTraktBaseURLInvalid
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if !isTraktLoopbackHost(u.Hostname()) {
			return errTraktBaseURLInvalid
		}
		return nil
	default:
		return errTraktBaseURLInvalid
	}
}

// TraktScrobbleFactory builds a TraktAdapter from operator config.
func TraktScrobbleFactory(client scrobble.Doer, cfg scrobble.AdapterConfig, secrets scrobble.SecretSource) (scrobble.Adapter, error) {
	if client == nil {
		return nil, fmt.Errorf("scrobble trakt adapter: nil client")
	}
	if secrets == nil {
		return nil, fmt.Errorf("scrobble trakt adapter: nil secret source")
	}
	baseURL := strings.TrimSpace(cfg.BaseURL)
	if baseURL == "" {
		baseURL = defaultTraktBaseURL
	}
	if err := validateTraktBaseURL(baseURL); err != nil {
		return nil, err
	}
	clientID, err := secrets.Secret(cfg.ClientIDRef)
	if err != nil {
		return nil, fmt.Errorf("scrobble trakt adapter: client id: %w", err)
	}
	if strings.TrimSpace(clientID) == "" {
		return nil, fmt.Errorf("scrobble trakt adapter: client id: resolved empty for ref %q", cfg.ClientIDRef)
	}
	return NewTraktAdapter(client, baseURL, clientID), nil
}
