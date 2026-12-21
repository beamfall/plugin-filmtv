package viewingorder

import "testing"

func TestRecommendation(t *testing.T) {
	guests := []string{"Guests include A", "Guests include B", "Guests include C"}
	for _, tc := range []struct {
		title    string
		episodes []string
		want     string
	}{
		{"The Simpsons", nil, "standalone"}, {"The Simpsons", []string{"Final story, Part 2"}, "continuity"}, {"Severance", nil, "unknown"}, {"American Crime Story", nil, "unknown"},
		{"Black Mirror", nil, "anthology"}, {"QI", nil, "game"}, {"Little Britain", nil, "sketch"}, {"Planet Earth III", nil, "factual"},
		{"A new series", guests, "guests"}, {"Late", append(guests, "Season Finale"), "continuity"},
		{"Test", []string{"Guests include A", "Guests include A", "Guests include A"}, "unknown"},
		{"Test", []string{"Standalone episode one", "Standalone episode two", "Standalone episode three"}, "anthology"},
		{"Test", []string{"New contestants one", "New contestants two", "New contestants three"}, "game"},
		{"", guests, "unknown"}, {"The Simpsons Story", nil, "unknown"},
	} {
		if got := Recommendation("filmtv", tc.title, tc.episodes); got != tc.want {
			t.Errorf("%q: got %q want %q", tc.title, got, tc.want)
		}
	}
	if Recommendation("other", "The Simpsons", guests) != "" {
		t.Fatal("foreign library")
	}
}

func TestAnyEpisode(t *testing.T) {
	if !AnyEpisode("standalone") || AnyEpisode("unknown") || AnyEpisode("continuity") || AnyEpisode("") {
		t.Fatal("only positive evidence allows independent viewing")
	}
}
