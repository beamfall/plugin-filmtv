package filmtv

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	sdk "github.com/beamfall/plugin-sdk"
	"golang.org/x/text/unicode/norm"
)

// AutoApplyThreshold is the Film & TV plugin's match-confidence cut for
// unattended identification: a candidate scoring at or above it
// auto-applies, below it queues for manual review. The cut encodes a
// fail-closed asymmetry — "wrong auto-application is worse than no match" — so
// the model biases toward Unmatched: 0.75 demands either an exact title or a
// strong title backed by a corroborating year. A merely-similar title with no
// year to disambiguate is held below this cut (see noCorroborationPenalty) so a
// generic single candidate (e.g. "Crash", "Gladiator") routes to the Unmatched
// queue rather than silently mislabelling a file. The composition root reads
// this when it registers the scorer with identify.
const AutoApplyThreshold = 0.75

// noCorroborationPenalty is subtracted from a non-exact title score when the
// filename carried no year to corroborate it. It is sized so the strongest
// non-exact title signal — a containment match (0.85) — lands at 0.60: still
// above the corpus resolution floor (sdktest.DefaultMatchThreshold, 0.5) so the
// candidate can still rank and resolve, but below AutoApplyThreshold (0.75) so
// it will not auto-apply without a human. Fixed subtraction preserves the
// relative ordering of no-year candidates. An exact title (1.0) is exempt: a
// fully-specified unique title is safe to auto-apply alone, and a genuine
// two-identical-title ambiguity is caught by the pipeline's fail-closed tie
// rule (identify.bestCandidate refuses to auto-apply a top-score tie), not the
// scorer.
const noCorroborationPenalty = 0.25

// episodeMissingPenalty is subtracted when the parse carries season/episode
// ordinals and the candidate carries only one of the two. It is deliberately
// tiny.
const episodeMissingPenalty = 0.05

// showLevelPenalty is subtracted when the parse carries season/episode
// ordinals and the candidate carries neither (every TV search result). The
// show-level candidate makes no claim about the episode to disagree with, so
// the penalty only orders it below a candidate whose ordinals agree, and
// never takes an exact title below AutoApplyThreshold.
const showLevelPenalty = 0.01

// regionFoldScore is the title similarity of a series title that differs from
// the candidate's only by a country qualifier on one side ("The Traitors UK"
// vs "The Traitors"). It is not a unique match: unless the candidate carries
// origin countries (CORE-4053), it cannot tell the national versions sharing
// the base title apart ("The Office" UK and US), and without a year it stays
// below AutoApplyThreshold. A candidate whose own title carries the same qualifier
// scores 1.0 and outranks it.
const regionFoldScore = 0.9

// joinedWordsScore is the title similarity of two titles that differ only in
// where their words break ("Spiderman" and "Spider-Man", "SWAT" and
// "S.W.A.T.", "MASH" and "M*A*S*H"). Only the exact year lifts it over
// AutoApplyThreshold: a missing year or one a year off leaves it for review, and
// an exactly spelled candidate outranks it.
const joinedWordsScore = 0.855

// originMismatchScore is the title similarity of a series whose filename names
// a country the candidate's origin countries do not include ("The Office US"
// against the UK series). It sits well under regionFoldScore so the wrong
// national version never auto-applies even with a corroborating year.
const originMismatchScore = 0.5

// seasonCountMismatchPenalty is subtracted when the file's season is past the
// candidate's season count: the candidate cannot hold that episode, so it is
// another show with the same title. Sized like episodeMismatchPenalty.
const seasonCountMismatchPenalty = 0.4

// episodeMismatchPenalty is subtracted when the parse and candidate both carry
// season/episode ordinals and they disagree — a strong wrong-episode signal
// that must not auto-apply. Sized to sink a full title+year match (1.0) below
// AutoApplyThreshold (0.75) so a mislabelled episode routes to the Unmatched
// queue rather than silently attaching to the wrong episode.
const episodeMismatchPenalty = 0.4

// Scorer scores how confidently an identification candidate matches a file's
// parsed Film & TV guess. It is the match-confidence half of the plugin's two
// compiled hooks, sibling to Parser. It is keyed by
// PluginID at the composition root, which adapts it to the domain-agnostic
// identify.MatchScorer seam (identify cannot import scan, so the root maps the
// scan-side ParsedMedia onto identify's twin and feeds candidate fields here).
//
// A Scorer given a show's absolute episode order (WithAbsoluteOrder) places an
// absolute-numbered file ("Show - 13") on its season and episode before the
// ordinals are compared; without one such a file carries no season, and the
// ordinals are not compared.
type Scorer struct {
	absoluteOrder []EpisodeRef
}

// NewScorer returns a ready Scorer.
func NewScorer() *Scorer { return &Scorer{} }

// WithAbsoluteOrder returns a copy of the Scorer that maps a parsed absolute
// episode number through episodes, the show's episode list (as
// DecodeTVmazeEpisodes reads it), with AbsoluteEpisode (CORE-0362). A number
// the list cannot place is scored as parsed.
func (s *Scorer) WithAbsoluteOrder(episodes []EpisodeRef) *Scorer {
	return &Scorer{absoluteOrder: slices.Clone(episodes)}
}

// Score weighs one candidate against the parsed guess and returns a confidence
// in [0,1]. The model is deliberately simple for v1:
//
//   - Title similarity (weight 0.7) dominates — an exact normalized match scores
//     1.0, an episode's series title equal but for a country qualifier on one
//     side regionFoldScore, a whole-word containment (one title inside the other)
//     0.85, otherwise a
//     token-overlap (Jaccard) ratio. A blank parsed or candidate title is a
//     hard zero — nothing to match on.
//   - A containment that covers less than nearCompleteShare of the longer
//     title's words takes partialContainmentPenalty, so it never auto-applies.
//   - Year agreement (weight 0.3) corroborates: an exact year match adds the
//     full weight, ±1 (release-vs-air-year drift) adds half, a conflicting year
//     adds nothing.
//   - Season/episode agreement breaks same-title episode ambiguity: a matching
//     pair keeps the title/year score; a show-level candidate that carries
//     no ordinals takes the tiny showLevelPenalty, a candidate carrying only
//     one the small episodeMissingPenalty, and a disagreeing pair the large
//     episodeMismatchPenalty fail-closed hit.
//   - TMDB popularity is not part of this scalar score. Core's ranking layer
//     sees the candidate set and uses popularity only to break exact score ties.
//
// When the parse carried no year there is nothing to corroborate the title, so
// the fail-closed asymmetry applies: an *exact* title still scores
// 1.0 (safe to auto-apply alone), but a *non-exact* title, a country-folded
// one included, is docked
// noCorroborationPenalty so it cannot clear AutoApplyThreshold on title
// similarity alone — a mediocre single candidate with no year disambiguation
// routes to Unmatched rather than auto-applying. A genuine two-identical-title
// ambiguity is caught upstream by identify.bestCandidate's tie rule.
//
// Candidate.Year/Season/Episode are 0 when the candidate carried none, matching
// the sdk convention.
func (s Scorer) Score(candidate sdk.Candidate, parsed sdk.ParsedMedia) float64 {
	title, unique := titleScore(parsed, candidate.Title, candidate.OriginCountries)
	if title == 0 {
		return 0
	}
	base := baseScore(title, unique, parsed, candidate)
	parsed = s.placeAbsolute(parsed)
	penalized := base - episodePenalty(parsed, candidate) - seasonCountPenalty(parsed, candidate)
	return clampUnit(penalized)
}

// baseScore is the title+year confidence before the season/episode and
// popularity adjustments: the no-year fail-closed verdict when the parse
// carried no year, else the weighted title+year blend.
func baseScore(title float64, unique bool, parsed sdk.ParsedMedia, candidate sdk.Candidate) float64 {
	if parsed.Year == 0 {
		return noYearScore(title, unique)
	}
	const titleWeight, yearWeight = 0.7, 0.3
	blend := titleWeight*title + yearWeight*yearScore(parsed.Year, candidate.Year)
	if title == containmentScore && partialContainment(parsed.Title, candidate.Title) {
		blend -= partialContainmentPenalty
	}
	return blend
}

// noYearScore is the fail-closed verdict when the filename carried no year: an
// exact title (1.0), or a series title whose country qualifier agrees,
// passes through — a unique title needs no corroboration — while any weaker
// title is docked noCorroborationPenalty (floored at 0) so it falls below
// AutoApplyThreshold and defers to manual review.
func noYearScore(title float64, unique bool) float64 {
	if title == 1 || unique {
		return title
	}
	if docked := title - noCorroborationPenalty; docked > 0 {
		return docked
	}
	return 0
}

// placeAbsolute gives an absolute-numbered parse with no season the season
// and episode the absolute order places it on, so episodePenalty compares
// them with an episode-level candidate's. A parse the order cannot place, or
// one that already carries a season, is returned unchanged.
func (s Scorer) placeAbsolute(parsed sdk.ParsedMedia) sdk.ParsedMedia {
	if parsed.AbsoluteOrdinal < 1 || len(s.absoluteOrder) == 0 {
		return parsed
	}
	if _, hasSeason := sequenceOrdinal(parsed.Sequence); hasSeason {
		return parsed
	}
	first, ok := AbsoluteEpisode(s.absoluteOrder, parsed.AbsoluteOrdinal)
	if !ok {
		return parsed
	}
	// Only the first episode is placed: an absolute range is compared by its
	// start.
	placed := parsed
	placed.Sequence, placed.Index, placed.IndexEnd = strconv.Itoa(first.Season), first.Number, 0
	return placed
}

// episodePenalty returns the ordinal penalty for the parsed/candidate pair.
// The parse carries season in Sequence (decimal-compatible text) and
// episode in Index; the candidate carries them as integers.
func episodePenalty(parsed sdk.ParsedMedia, candidate sdk.Candidate) float64 {
	// The parse writes Season 0 ("Specials") as Sequence "0" and no season as
	// "", so text that starts with a digit is an ordinal even when it is 0.
	parsedSeason, hasSeason := sequenceOrdinal(parsed.Sequence)
	if !hasSeason || parsed.Index == 0 {
		return 0
	}
	// A candidate ordinal of 0 is a genuine one (a Specials season) only when
	// the source said so through the Present flag; a bare 0 is "not carried".
	carriesSeason := candidate.Sequence != 0 || candidate.SequencePresent
	carriesEpisode := candidate.Index != 0 || candidate.IndexPresent
	if !carriesSeason && !carriesEpisode {
		return showLevelPenalty
	}
	if !carriesSeason || !carriesEpisode {
		return episodeMissingPenalty
	}
	if parsedSeason == candidate.Sequence && coversEpisode(parsed, candidate.Index) {
		return 0
	}
	return episodeMismatchPenalty
}

// seasonCountPenalty returns seasonCountMismatchPenalty when the candidate
// reports a season count and the parsed season lies beyond it, else 0. A
// candidate with no count (0) never penalizes, and Season 0 never exceeds one.
func seasonCountPenalty(parsed sdk.ParsedMedia, candidate sdk.Candidate) float64 {
	season, ok := sequenceOrdinal(parsed.Sequence)
	if !ok || candidate.SeasonCount <= 0 || season <= candidate.SeasonCount {
		return 0
	}
	return seasonCountMismatchPenalty
}

// originHasRegion reports whether origin (ISO 3166-1 alpha-2 codes) includes
// the country a regionAliases spelling stands for; "uk" is ISO "GB".
func originHasRegion(origin []string, region string) bool {
	code := strings.ToUpper(region)
	if code == "UK" {
		code = "GB"
	}
	return slices.ContainsFunc(origin, func(c string) bool { return strings.EqualFold(strings.TrimSpace(c), code) })
}

// coversEpisode reports whether episode falls in the parsed episode range:
// Index alone, or Index through IndexEnd for a multi-episode file
// ("S01E03E04" covers episodes 3 and 4), so each episode the file holds
// agrees with it (CORE-0362).
func coversEpisode(parsed sdk.ParsedMedia, episode int) bool {
	last := max(parsed.Index, parsed.IndexEnd)
	return parsed.Index <= episode && episode <= last
}

// sequenceOrdinal parses a ParsedMedia.Sequence season token to its integer
// part. ok is false for empty or non-numeric text (no season), and true for
// "0", which is Season 0.
func sequenceOrdinal(s string) (n int, ok bool) {
	for _, r := range s {
		if r < '0' || r > '9' {
			break
		}
		n, ok = n*10+int(r-'0'), true
	}
	return n, ok
}

// clampUnit pins a score to the [0,1] contract range.
func clampUnit(v float64) float64 {
	switch {
	case v < 0:
		return 0
	case v > 1:
		return 1
	default:
		return v
	}
}

// titleScore is the normalized title similarity in [0,1]: exact match 1.0,
// an episode's series title equal but for a country qualifier
// regionFoldScore (1.0 when both carry the same one), equal but for word breaks
// joinedWordsScore, whole-word containment 0.85, else
// Jaccard token overlap. Either title blank yields 0. unique reports a match
// that needs no year to auto-apply.
func titleScore(parsed sdk.ParsedMedia, candTitle string, origin []string) (score float64, unique bool) {
	a := normalizeTitle(parsed.Title)
	b := normalizeTitle(candTitle)
	if a == "" || b == "" {
		return 0, false
	}
	if a == b {
		return 1, true
	}
	if parsed.Class == "episode" {
		aBase, aRegion := splitRegion(parsed.Title)
		bBase, bRegion := splitRegion(candTitle)
		// Even slightly different base titles can clear the threshold on
		// token overlap and year. Resolve explicit conflicts before fallback.
		if aRegion != "" && bRegion != "" && aRegion != bRegion {
			if aBase == bBase {
				return originMismatchScore, false
			}
			return 0, false
		}
		if aBase == bBase {
			switch {
			case aRegion == bRegion:
				return 1, true
			case aRegion != "" && bRegion == "" && len(origin) > 0:
				// The filename names a country and the candidate carries its
				// origin (CORE-4053): agreement is the same show, disagreement
				// is the other country's version.
				if originHasRegion(origin, aRegion) {
					return 1, true
				}
				return originMismatchScore, false
			default:
				return regionFoldScore, false
			}
		}
	}
	if strings.ReplaceAll(a, " ", "") == strings.ReplaceAll(b, " ", "") {
		return joinedWordsScore, false
	}
	aWords, bWords := strings.Fields(a), strings.Fields(b)
	if containsWords(aWords, bWords) || containsWords(bWords, aWords) {
		return containmentScore, false
	}
	return jaccard(aWords, bWords), false
}

// containmentScore is the title similarity of a title whose words run, whole
// and in order, inside the other's. A match inside a word ("Alien" in
// "Aliens") is no containment.
const containmentScore = 0.85

// nearCompleteShare is the share of the longer title's words a containment
// must cover to auto-apply with an agreeing year: four words of five.
const nearCompleteShare = 0.8

// partialContainmentPenalty is subtracted from a year-corroborated score when
// the title is a containment short of nearCompleteShare. It is sized so the
// strongest such score (containment with an exact year, 0.895) lands below
// AutoApplyThreshold: "It" inside "It Follows" or "Heat" inside "The Heat"
// does not auto-apply even when the years agree. Without a parsed year the
// containment is already docked by noCorroborationPenalty.
const partialContainmentPenalty = 0.2

// partialContainment reports whether one title's words run inside the
// other's but cover less than nearCompleteShare of the longer one.
func partialContainment(parsedTitle, candTitle string) bool {
	aWords, bWords := strings.Fields(normalizeTitle(parsedTitle)), strings.Fields(normalizeTitle(candTitle))
	if !containsWords(aWords, bWords) && !containsWords(bWords, aWords) {
		return false
	}
	shorter, longer := min(len(aWords), len(bWords)), max(len(aWords), len(bWords))
	return float64(shorter) < nearCompleteShare*float64(longer)
}

// containsWords reports whether inner occurs as a contiguous run of whole
// words in outer.
func containsWords(outer, inner []string) bool {
	if len(inner) == 0 || len(inner) > len(outer) {
		return false
	}
	for start := 0; start+len(inner) <= len(outer); start++ {
		if slices.Equal(outer[start:start+len(inner)], inner) {
			return true
		}
	}
	return false
}

// regionAliases maps the trailing country qualifiers a series title carries
// to tell national versions apart ("The Office US", "The Traitors (UK)") to
// one spelling.
var regionAliases = map[string]string{
	"us": "us", "usa": "us", "uk": "uk", "gb": "uk", "au": "au", "nz": "nz", "ca": "ca", "ie": "ie",
}

// splitRegion splits a title into its normalized base and a trailing country
// qualifier, or returns the normalized title and "" when it carries none. A
// qualifier is a parenthesised alias ("The Office (US)") or a bare
// all-capitals one ("The.Traitors.UK") on either side of the match. A
// lower-case word is never one: "This Is Us" ends on a word, not a country.
// A title that is only the qualifier keeps it.
func splitRegion(title string) (string, string) {
	title = strings.TrimSpace(title)
	cut, token := -1, ""
	if strings.HasSuffix(title, ")") {
		if open := strings.LastIndexByte(title, '('); open >= 0 {
			cut, token = open, strings.TrimSpace(title[open+1:len(title)-1])
		}
	} else {
		if sep := strings.LastIndexAny(title, " ._-"); sep >= 0 && title[sep+1:] == strings.ToUpper(title[sep+1:]) {
			cut, token = sep, title[sep+1:]
		}
	}
	region, ok := regionAliases[strings.ToLower(token)]
	base := normalizeTitle(title[:max(cut, 0)])
	if !ok || base == "" {
		return normalizeTitle(title), ""
	}
	return base, region
}

// yearScore corroborates the title: exact 1.0, ±1 year (release-vs-air drift)
// 0.5, otherwise 0. A zero candidate year (none parsed) is a non-signal, not a
// conflict — it scores 0.5 so a strong title still clears with a missing year.
func yearScore(parsedYear, candYear int) float64 {
	if candYear == 0 {
		return 0.5
	}
	switch diff := parsedYear - candYear; diff {
	case 0:
		return 1
	case 1, -1:
		return 0.5
	default:
		return 0
	}
}

// normalizeTitle decomposes the title (NFD), drops its accents, lower-cases it and drops apostrophes, strips other punctuation to
// spaces, spells "&" as "and", joins a lone "s" to the word before it, then
// collapses whitespace — so "The Matrix!" and "the matrix" compare equal.
func normalizeTitle(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	// Decomposing first turns every accent, composed or as macOS writes it
	// ("Ame" + U+0301 + "lie"), into a combining mark that is then dropped,
	// so the mark never reads as punctuation that splits the word.
	var base rune
	for _, r := range strings.ToLower(norm.NFD.String(s)) {
		if !unicode.Is(unicode.Mn, r) {
			base = r
		}
		switch {
		case unicode.Is(unicode.Mn, r) && foldsAccents(base):
			// An accent folds away: release names drop it ("JonBenet") where
			// the provider keeps it ("JonBenét"), CORE-4050.
		case unicode.Is(unicode.Mn, r):
			// Elsewhere the mark makes a different letter (kana voicing,
			// "ガンダム" is not "カンタム"): it stays with its letter.
			b.WriteRune(r)
		case plainLetters[r] != "":
			b.WriteString(plainLetters[r])
		case r == '&':
			// "Key & Peele" and "Key and Peele" are one title.
			b.WriteString(" and ")
		case isApostrophe(r):
			// An apostrophe joins its word: release names drop it ("A Mothers
			// Son") where the provider keeps it ("A Mother's Son"). Checked
			// first: the modifier letter apostrophe counts as a letter.
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			b.WriteRune(' ')
		}
	}
	// A release name that turned the apostrophe into a separator leaves a
	// lone "s" ("Ocean_s_Eleven"): it joins the word before it.
	words := strings.Fields(b.String())
	joined := words[:0]
	for _, w := range words {
		if w == "s" && len(joined) > 0 {
			joined[len(joined)-1] += w
			continue
		}
		joined = append(joined, w)
	}
	return strings.Join(joined, " ")
}

// plainLetters spells the Latin letters that have no accent to drop the way
// release names write them ("Kobenhavn" for "København", "Strasse" for
// "Straße"): Unicode does not decompose them.
var plainLetters = map[rune]string{
	'ß': "ss", 'æ': "ae", 'œ': "oe", 'ø': "o", 'ł': "l", 'đ': "d", 'ð': "d", 'þ': "th", 'ı': "i",
}

// foldsAccents reports whether a combining mark on base is an accent a
// release name may drop: Latin, Greek and Cyrillic letters, and the vowel
// points of Hebrew and Arabic.
func foldsAccents(base rune) bool {
	return unicode.In(base, unicode.Latin, unicode.Greek, unicode.Cyrillic, unicode.Hebrew, unicode.Arabic)
}

// isApostrophe reports whether r is one of the marks titles use as an
// apostrophe: the typewriter and typographic quotes, the modifier letter and
// the backtick.
func isApostrophe(r rune) bool {
	switch r {
	case '\'', '\u2019', '\u2018', '\u02bc', '`':
		return true
	}
	return false
}

// jaccard is the token-set overlap ratio |A∩B| / |A∪B| in [0,1].
func jaccard(a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	set := make(map[string]bool, len(a))
	for _, t := range a {
		set[t] = true
	}
	union := make(map[string]bool, len(a)+len(b))
	for _, t := range a {
		union[t] = true
	}
	intersect := 0
	for _, t := range b {
		if set[t] {
			intersect++
			delete(set, t) // count each shared token once
		}
		union[t] = true
	}
	return float64(intersect) / float64(len(union))
}
