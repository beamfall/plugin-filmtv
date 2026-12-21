// Package viewingorder recommends a default for virtual TV from local catalogue data.
package viewingorder

import (
	"strings"
	"unicode"
)

// Recommendation returns a reason code for the host. Unknown formats stay ordered.
// This deliberately does not use comedy, animation or documentary as a proxy
// for independence. All three can carry season-long stories.
func Recommendation(plugin, title string, episodes []string) string {
	if plugin != "filmtv" {
		return ""
	}
	name := normalize(title)
	if name == "" {
		return "unknown"
	}
	// Require repeated evidence from distinct episodes. A single guest or
	// a series premiere mentioning a contest is not sufficient.
	seen := make(map[string]bool)
	guests, games, independent := 0, 0, 0
	for _, text := range episodes {
		key := normalize(text)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		phrase := " " + key + " "
		switch {
		case contains(phrase, "previously on", "to be continued", "picks up where", "part two", "part 2", "chapter two", "chapter 2", "season finale", "eliminated", "elimination"):
			return "continuity"
		case contains(phrase, "musical guest", "tonight s guests", "tonights guests", "guests include", "this week s guests"):
			guests++
		case contains(phrase, "new contestants", "celebrity panel", "two teams compete", "quiz show"):
			games++
		case contains(phrase, "standalone story", "self contained story", "stand alone episode", "standalone episode"):
			independent++
		}
	}
	switch name {
	case "the simpsons", "family guy", "american dad", "looney tunes", "tom and jerry", "spongebob squarepants", "mr bean":
		return "standalone"
	case "black mirror", "the twilight zone", "inside no 9", "love death robots", "alfred hitchcock presents":
		return "anthology"
	case "saturday night live", "key and peele", "key peele", "monty python s flying circus", "little britain", "portlandia", "chappelle s show", "mr show with bob and david":
		return "sketch"
	case "planet earth", "planet earth ii", "planet earth iii", "blue planet ii", "the blue planet", "frozen planet", "frozen planet ii", "how it s made", "mythbusters", "dirty jobs", "diners drive ins and dives", "it s me or the dog", "its me or the dog", "dogs behaving very badly", "the reluctant traveler with eugene levy":
		return "factual"
	case "jeopardy", "wheel of fortune", "the price is right", "qi", "would i lie to you", "whose line is it anyway":
		return "game"
	}
	for _, rule := range []struct {
		count  int
		reason string
	}{{guests, "guests"}, {games, "game"}, {independent, "anthology"}} {
		if rule.count >= 3 && rule.count*3 >= len(seen)*2 {
			return rule.reason
		}
	}
	return "unknown"
}

func normalize(text string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }), " ")
}

func contains(text string, patterns ...string) bool {
	for _, pattern := range patterns {
		if strings.Contains(text, " "+pattern+" ") {
			return true
		}
	}
	return false
}

// AnyEpisode reports whether the recommendation allows independent playback.
func AnyEpisode(reason string) bool {
	switch reason {
	case "standalone", "anthology", "game", "sketch", "factual", "guests":
		return true
	}
	return false
}
