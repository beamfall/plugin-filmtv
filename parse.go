// This file is the Film & TV filename parser hook (GuessIt-class):
// movie-vs-episode classification, year extraction, and release-name cleanup
// for unidentified Media. It implements the SDK's scan-side FilenameParser
// seam.
package filmtv

import (
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/beamfall/plugin-filmtv/internal/mediaimport"
	sdk "github.com/beamfall/plugin-sdk"
)

// PluginID is the canonical plugin identifier; bundle.go's Bundle().ID
// references this constant — scan resolves the parser through the
// Library's plugin binding.
const PluginID = "filmtv"

// Parser implements scan.FilenameParser with stdlib-only filename heuristics.
type Parser struct{}

// New returns a ready Parser.
func New() *Parser { return &Parser{} }

// episodeWords are the words that name an episode number: English, French
// ("épisode"), Italian ("episodio"), Spanish ("capítulo", "cap"), German
// ("Folge") and the short "ep". Names are ASCII-folded only, so an accented
// letter is matched in either case, precomposed or as a letter and a
// combining acute accent (U+0301).
const episodeWords = `(?:e\x{301}?|\x{e9}|\x{c9})pisode|episodio|cap(?:i\x{301}?|\x{ed}|\x{cd})tulo|cap|folge|ep`

var (
	// SxxEyy, also written "S01.E01" or "S01 E01". The multi-episode tail
	// (E02, -E02, -S01E02, ...) is read by episodeChain, not this pattern.
	reSeasonEpisode = regexp.MustCompile(`s(\d{1,2})[ ._]?e(\d{1,4})`)
	// One further episode token of a multi-episode file, anchored at the end of
	// the previous one: an optional separator, an optional repeated season, Eyy.
	// Groups: the repeated season (empty when absent), the episode.
	reEpisodeChainLink = regexp.MustCompile(`^[-+._ ]?(?:s(\d{1,2}))?e(\d{1,3})`)
	// "season X episode Y" long form, in English or another language's words
	// ("Saison 01 Episode 38", "Temporada 1 Capítulo 25", "Staffel 2 Folge 3",
	// "Temp.2 [Cap.209]"). The pair is evidence enough on its own; a lone
	// season or episode word is not (seasonFolderEpisode). Neither word nor
	// the episode number runs into a letter or digit ("ep 720p" is no
	// episode), but a release revision may follow it ("Episode 03v2"). Groups: the token, the season, the episode word, the episode.
	reSeasonEpisodeWords = regexp.MustCompile(`(?:^|[^\pL\pN])((?:season|saison|temporada|temp|staffel|stagione|sezon)[ ._-]*(\d{1,2})[ ._,()\[\]-]*(` + episodeWords + `)[ ._-]*(\d{1,4})(?:v\d{1,2})?)(?:$|[^\pL\pN])`)
	// A "TxxEyy" code, the Spanish and Portuguese SxxEyy (T for temporada),
	// with both numbers padded so a title word ("T2") never matches. Groups:
	// the token, the season, the episode.
	reTemporadaEpisode = regexp.MustCompile(`(?:^|[^\pL\pN])(t(\d{2})e(\d{2,3}))(?:$|[^\pL\pN])`)
	// One further episode token of a TxxEyy multi-episode file, as
	// reEpisodeChainLink with a repeated "Txx" season ("T01E01-T01E02").
	reTemporadaChainLink = regexp.MustCompile(`^[-+._ ]?(?:t(\d{1,2}))?e(\d{1,3})`)
	// "Episode S.EE" ("Episode 1.22", "Folge 2.04"): a season and a padded
	// episode number after an episode word (dottedEpisode). Groups: the token,
	// the season, the episode.
	reEpisodeDotted = regexp.MustCompile(`(?:^|[^\pL\pN])((?:` + episodeWords + `)[ ._-]*(\d{1,2})\.(\d{2,3})(?:v\d{1,2})?)(?:$|[^\pL\pN])`)
	// The word after a bit depth ("1.10-bit", "10.bits"): video encoding,
	// not part of an episode code (isBitDepth).
	reBitDepth = regexp.MustCompile(`^[ ._-]?bits?(?:$|[^\pL\pN])`)
	// An episode number with no season: after an episode word ("Ep 14",
	// "Folge 3", "Cap.209") or a bare "e" ("E10"), or before "seriya" ("08
	// seriya"). Read only in a season folder, which supplies the season
	// (seasonFolderEpisode). Groups: the token, the episode word, its
	// number, the bare-e number, the seriya number.
	reEpisodeOnly = regexp.MustCompile(`(?:^|[^\pL\pN])((` + episodeWords + `)[ ._-]*(\d{1,4})(?:v\d{1,2})?|e(\d{2,3})(?:v\d{1,2})?|(\d{1,3})[ ._-]*seriya)(?:$|[^\pL\pN])`)
	// reEpisodeWord is the episode-word alternative of reEpisodeOnly alone, with
	// the same first three groups, so a bare "E14" cannot hide a later word.
	reEpisodeWord = regexp.MustCompile(`(?:^|[^\pL\pN])((` + episodeWords + `)[ ._-]*(\d{1,4})(?:v\d{1,2})?)(?:$|[^\pL\pN])`)
	// XxYY shorthand (e.g. 3x07); guarded so a resolution like 1920x1080 never
	// matches (those numbers are far larger than a season/episode). A range
	// ("1x01-1x02-1x03") is read by episodeChain with reSeasonXChainLink.
	reSeasonX = regexp.MustCompile(`\b(\d{1,2})x(\d{1,3})\b`)
	// reAudioLayoutBefore matches the text before an "NxM" candidate when that
	// candidate is the tail of an audio channel layout count: an audio codec
	// word (with its HD/MA/ES suffixes), then any earlier "5.1x2 +" layouts,
	// then the layout's leading digit and dot ("AC3 5.1x2+2.0x3",
	// "DTS-HD MA 5.1x2"). "Babylon.5.1x02" has no codec word, so stays a code.
	reAudioLayoutBefore = regexp.MustCompile(`(?:ac-?3|e-?ac-?3|ddp?|truehd|atmos|flac|aac|opus|mp3|l?pcm|dts(?:[ ._-]?(?:hd|es|x))*(?:[ ._-]?(?:ma|hra))?)[ ._-]*(?:\d\.\d(?:x\d+)?\s*\+\s*)*\d\.$`)
	// reGluedResolution splits a resolution glued to an SxxEyy episode
	// ("E1231080p": episode 123; "E10561080p": episode 1056).
	reGluedResolution = regexp.MustCompile(`^(\d{1,4}?)(?:240|360|480|540|576|720|1080|1440|2160|4320)[pi](?:[^\pL\pN]|$)`)
	// One further XxYY token of a multi-episode shorthand range. Groups: the
	// season, the episode.
	reSeasonXChainLink = regexp.MustCompile(`^-(\d{1,2})x(\d{1,3})`)
	// A season-by-episode code with a bare "e" ("1e01-Yesterday's Jam"), at
	// the start of the name or after a separator and not followed by a letter
	// or digit, so a checksum tag ("[4E01A2B3]") never matches. Read only with
	// episode context (bareSeasonEpisode). Groups: the season, the episode.
	reSeasonE = regexp.MustCompile(`(?:^|[ ._-])(\d{1,2})e(\d{2,3})(?:$|[^a-z0-9])`)
	// A compact season-and-episode code with no "e" ("S0101": season 01,
	// episode 01), after a separator and not followed by a letter or digit.
	// A film can carry the same shape ("Agent S0101"), so it is read only with
	// episode context (compactSeasonEpisode, CORE-2554). Groups: the season,
	// the episode.
	reCompactSeason = regexp.MustCompile(`(?:^|[ ._-])s(\d{2})(\d{2})(?:$|[^a-z0-9])`)
	// A leading "season episode" number pair ("3 01 From Hell"). Only read in
	// a season folder (leadingEpisode): a film name can start with two numbers
	// too ("3 10 to Yuma"). Groups: season, episode.
	reLeadingNumbers = regexp.MustCompile(`^(\d{1,2})[ ._-]+(\d{2,3})(?:$|[ ._-])`)
	// An absolute episode number after a series name: zero-padded to four
	// digits ("Dealbreakers Talk Show 0001"), or two to four digits after
	// " - " ("Naruto - 001", "Mob Psycho 100 - 09", "One Piece - 1071"), where
	// a release revision may follow ("Show - 12v2"). A single digit after
	// " - " is no episode: it numbers a film sequel ("Movie - 2") as often.
	// It ends the title, or an episode title follows it after " - " ("Show -
	// 001 - Title"). The title cut may leave the separator or bracket that
	// opened the release noise. Read only with episode context
	// (episodeContext). Groups: the separator and digits of the four-digit
	// form, the digits of the dashed form.
	// A cour or season marker ending an anime series name ("Kingdom 3rd Season",
	// "Show Season 2", "Show S2", "Show Part 2"): the season number is one of
	// the groups.
	reSeasonSuffix = regexp.MustCompile(`[ ._]+(?:(\d{1,2})(?:st|nd|rd|th)[ ._]+season|season[ ._]+(\d{1,2})|s(\d{1,2})|part[ ._]+(\d{1,2}))$`)
	// A dashed absolute range ending the name ("Show - 01 - 02", "Show - 01-02"):
	// the first and last episode numbers.
	reAbsoluteRange   = regexp.MustCompile(`[ ._]-[ ._](\d{2,3})[ ._]*-[ ._]*(\d{2,3})(?:[ ._\-\[(]*$)`)
	reAbsoluteEpisode = regexp.MustCompile(`(?:([ ._-])(0\d{3})|[ ._]-[ ._](\d{2,4})(?:v\d{1,2})?)(?:[ ._\-\[(]*$|[ ._]-[ ._])`)
	// A CRC32 checksum bracket an anime release carries ("[ABCD1234]"):
	// release noise, never title text, and a sign the file is an episode.
	reChecksum = regexp.MustCompile(`(?i)\[[0-9a-f]{8}\]`)
	// An air date naming a dated (daily) episode: YYYY-MM-DD, also with ".",
	// "_" or " " separators, not inside a longer run of letters or digits
	// (an underscore still separates it, unlike a \b boundary). Calendar-checked
	// in code. Groups: year, month, day.
	reAirDate = regexp.MustCompile(`(?:^|[^a-z0-9])((?:19|20)\d{2})[-._ ](\d{2})[-._ ](\d{2})(?:$|[^a-z0-9])`)
	// A folder that holds one season of a series: the series name is then the
	// folder above it. The season word may follow the series name ("The IT
	// Crowd  Series 3"). Groups: the series prefix, the season number of the
	// worded form, the season number of the "s1" form.
	reSeasonFolder = regexp.MustCompile(`^(?:(?:(.*?)[ ._-]+)?(?:season|series)[ ._-]*(\d{1,4})|s(\d{1,2})|specials)$`)
	// An extras label numbered by season but not by episode ("3.x Out Takes",
	// "3x Set Tour"): never a film. Groups: the season, the label.
	reSeasonExtra = regexp.MustCompile(`^(\d{1,2})[ ._-]*x[ ._-]+([a-z].*)$`)
	// Release-group brackets in front of a series name ("[Group] Show - S01E01"),
	// adjacent or separated ("[Fansub].[Group]").
	reLeadingGroups = regexp.MustCompile(`^(?:[\s._-]*\[[^\]]*\])+`)
	// reSitePrefix matches a torrent site's name in front of a release,
	// bracketed or followed by a spaced hyphen ("[www.Site.com] ",
	// "www.Site.com - ") (CORE-2704).
	reSitePrefix = regexp.MustCompile(`(?i)^\s*(?:[\[(]\s*www\.[a-z0-9-]+(?:\.[a-z0-9-]+)+\s*[\])]|www\.[a-z0-9-]+(?:\.[a-z0-9-]+)+\s+-)\s*`)
	// reSiteGroup matches a site name in leading brackets: a release-group
	// bracket for the fansub episode form ("[www.Site.org] Naruto - 001").
	reSiteGroup = regexp.MustCompile(`(?i)^\s*\[\s*www\.[^\[\]]*\]`)
	// reLeadingChecksums matches the checksum brackets and parenthesized
	// year that open a name, up to its first other bracket or word.
	reLeadingChecksums = regexp.MustCompile(`(?i)^(?:[\s._-]*(?:\[[0-9a-f]{8}\]|\((?:19|20)\d\d\)))+`)
	// A video resolution token: 480p, 1080i, 2160p.
	reResolution = regexp.MustCompile(`^\d{3,4}[pi]$`)
	// A 4-digit year, optionally parenthesized; range-guarded to 1900–2099 in
	// code (the regexp only narrows the century).
	reYear         = regexp.MustCompile(`[(（]?\b(19\d{2}|20\d{2})\b[)）]?`)
	providerIDTags = []providerIDTag{
		{provider: "tmdb", pattern: regexp.MustCompile(`(?i)(?:\{tmdb(?:id)?-(\d+)\}|\[tmdbid-(\d+)\])`)},
		{provider: "imdb", pattern: regexp.MustCompile(`(?i)(?:\{imdb-(tt\d+)\}|\[imdbid-(tt\d+)\])`)},
		{provider: "tvdb", pattern: regexp.MustCompile(`(?i)(?:\{tvdb-(\d+)\}|\[tvdbid-(\d+)\])`)},
		{provider: "anidb", pattern: regexp.MustCompile(`(?i)\{anidb-(\d+)\}`)},
	}
)

type providerIDTag struct {
	provider string
	pattern  *regexp.Regexp
}

// EpisodeTitleField is the plugin-declared Media field that carries an
// episode's own name ("Earthfall"), parsed from the text after the episode
// token. ParsedMedia.Title stays the series name: it is the provider search
// query and the scorer's input.
const EpisodeTitleField = "episode-title"

// AlternateTitleField is the plugin-declared Media field that carries the
// second title of a dual-titled name ("Голубая волна | Blue Crush"): the title
// in another script, kept beside the Latin one ParsedMedia.Title searches by.
const AlternateTitleField = "alternate-title"

// EditionField is the plugin-declared Media field that carries a film's
// edition ("Director's Cut", "Extended", "IMAX"), extracted from the filename
// or folder name by the parser.
const EditionField = "edition"

// AirDateField is the declared date Media field that carries an episode's air
// date. The parser fills it for a dated episode ("Show 2023-03-01.mkv");
// identification fills it from the provider.
const AirDateField = "air-date"

// FileDateField and FileShowYearField are what the path itself says about an
// episode: the date a dated episode is named for, and the year beside the
// show's name ("BG (2003)"). Only the parser writes them, so a file can be
// renamed without taking on a date or year from an NFO or a provider.
const (
	FileDateField     = "file-date"
	FileShowYearField = "file-show-year"
)

// releaseNoise is the lower-cased set of release-name tokens that always mark
// the end of a real title: sources, codecs and audio formats that are not
// ordinary words. Resolutions are matched by reResolution. A hyphenated or
// dotted tag is listed joined ("web-dl" and "h.264" tokenize as two tokens and
// are looked up as "webdl" and "h264").
var releaseNoise = map[string]bool{
	"4k": true, "uhd": true,
	"bluray": true, "brrip": true, "bdrip": true, "bdremux": true,
	"webrip": true, "webdl": true, "hdrip": true, "dvdrip": true,
	"hdtv": true, "pdtv": true, "sdtv": true, "remux": true,
	"x264": true, "x265": true, "h264": true, "h265": true, "hevc": true,
	"xvid": true, "divx": true, "av1": true, "10bit": true,
	"aac": true, "aac2": true, "ac3": true, "eac3": true, "dts": true,
	"dd5": true, "ddp5": true, "truehd": true, "hdr10": true,
	// Dynamic-range, audio and streaming-source tags that are not words
	// (CORE-2470: "Ted.Lasso.S03E08.DV.2160p" must not be titled "DV"). A
	// "+" is not a token separator, so "HDR10+" is looked up whole.
	"dovi": true, "hdr10+": true, "hdr10plus": true, "hlg": true, "sdr": true,
	"ddp": true, "avc": true,
	"atvp": true, "amzn": true, "dsnp": true, "hmax": true,
	// French and Scandinavian language and subtitle tags (CORE-2704).
	"vostfr": true, "truefrench": true, "subfrench": true,
	"vff": true, "vfq": true, "vf2": true, "swesub": true,
}

// releaseWords are release tags that are also ordinary words, so one can sit
// inside a real title ("Internal Affairs", "Extended Family", "Charlotte's
// Web"). Such a word ends the title only when a release tag follows it; the
// ones mapped to true also end it as the last word of the name
// ("Cool.Movie.PROPER").
var releaseWords = map[string]bool{
	"proper": true, "repack": true, "rerip": true, "extended": true,
	"unrated": true, "internal": true, "uncut": true, "remastered": true,
	// Short tags that can still be words or initials in a real title
	// ("The HDR Story"): noise only before more release tags or at the end.
	"dv": true, "hdr": true, "atmos": true,
	"imax": true, "nordic": true, "ita": true, "eng": true,
	"web": false, "multi": false, "dubbed": false, "subbed": false,
}

// Parse derives a best-guess ParsedMedia from a path and its local NFO evidence.
// probe is accepted to satisfy the seam shape but not read. ok is
// true only when a non-empty Title was extracted.
func (p *Parser) Parse(path string, probe sdk.ParseProbe) (sdk.ParsedMedia, bool) {
	_ = probe // probe rides the seam for future parsers.

	name, ok := parseName(path)
	if !ok {
		return sdk.ParsedMedia{}, false
	}
	parsed := name.parsed
	parsed.ProviderIDs, parsed.HintSource = providerIDHints(path)
	return parsed, true
}

// Library family scopes (Bundle.FamilyScopes values) that decide TV versus
// film parsing.
const (
	familyScopeTV   = "tvshows"
	familyScopeFilm = "films"
)

// ParseWithContext implements sdk.ContextFilenameParser. Film and TV provider
// hints are file-local, so bounded directory-count context does not alter
// them. The Library's family scope is the authority for TV versus film
// parsing; only an unset or unrecognised scope keeps the folder-name
// heuristic (nearestLibraryFolder).
func (p *Parser) ParseWithContext(path string, probe sdk.ParseProbe, ctx sdk.ParseContext) (sdk.ParsedMedia, bool) {
	_ = probe
	name, ok := parseName(scopedPath(path, ctx.FamilyScope))
	if !ok {
		return sdk.ParsedMedia{}, false
	}
	parsed := name.parsed
	parsed.ProviderIDs, parsed.HintSource = providerIDHints(path)
	return parsed, true
}

// scopedPath returns path with its library-folder context made to agree with
// scope: ancestor folders named for the other kind of library are renamed so
// they stop counting, and a folder of the scope's own kind is rooted above
// the rest, where nearestLibraryFolder finds it when no nearer one exists.
// An unrecognised scope returns path unchanged. Only the folder context moves;
// the file name and every show, season and film folder keep their text.
func scopedPath(path, scope string) string {
	var own, other map[string]bool
	var root string
	switch scope {
	case familyScopeTV:
		own, other, root = tvFolders, filmFolders, "tv"
	case familyScopeFilm:
		own, other, root = filmFolders, tvFolders, "movies"
	default:
		return path
	}
	folders := strings.Split(filepath.ToSlash(filepath.Dir(path)), "/")
	for i, folder := range folders {
		if lower := asciiLower(folder); other[lower] && !own[lower] {
			folders[i] = "_" + folder
		}
	}
	return root + "/" + strings.Join(folders, "/") + "/" + filepath.Base(path)
}

// ParseMediaFields implements sdk.MediaFieldParser: an episode file whose name
// carries the episode's own title yields it as the EpisodeTitleField Media
// field. It reads the path only, so it agrees with Parse on what is an episode.
func (p *Parser) ParseMediaFields(path string, _ sdk.ParseProbe) []sdk.ParsedTextField {
	name, ok := parseName(path)
	if !ok {
		return nil
	}
	var fields []sdk.ParsedTextField
	if name.parsed.Class == "episode" && name.episodeTitle != "" {
		fields = append(fields, sdk.ParsedTextField{Name: EpisodeTitleField, Text: name.episodeTitle})
	}
	if name.alternateTitle != "" {
		fields = append(fields, sdk.ParsedTextField{Name: AlternateTitleField, Text: name.alternateTitle})
	}
	if name.parsed.Class == "movie" && name.edition != "" {
		fields = append(fields, sdk.ParsedTextField{Name: EditionField, Text: name.edition})
	}
	return fields
}

// ParseTypedMediaFields implements sdk.TypedMediaFieldParser, which Core
// prefers over ParseMediaFields: the same fields plus what only naming reads
// (FileDateField, FileShowYearField) and, for a dated episode, its air date as
// the AirDateField date.
func (p *Parser) ParseTypedMediaFields(path string, _ sdk.ParseProbe) []sdk.ParsedField {
	name, ok := parseName(path)
	if !ok {
		return nil
	}
	var fields []sdk.ParsedField
	if name.parsed.Class == "episode" && name.episodeTitle != "" {
		fields = append(fields, sdk.ParsedField{Name: EpisodeTitleField, Text: name.episodeTitle})
	}
	if name.parsed.Class == "episode" && !name.airDate.IsZero() {
		fields = append(fields,
			sdk.ParsedField{Name: AirDateField, Date: name.airDate},
			sdk.ParsedField{Name: FileDateField, Date: name.airDate})
	}
	if name.parsed.Class == "episode" && name.parsed.Year > 0 {
		fields = append(fields, sdk.ParsedField{Name: FileShowYearField, Text: strconv.Itoa(name.parsed.Year)})
	}
	if name.alternateTitle != "" {
		fields = append(fields, sdk.ParsedField{Name: AlternateTitleField, Text: name.alternateTitle})
	}
	if name.parsed.Class == "movie" && name.edition != "" {
		fields = append(fields, sdk.ParsedField{Name: EditionField, Text: name.edition})
	}
	return fields
}

// nameParse is the path-only parse of one file name: the parsed fields
// (without provider hints), the alternate title of a dual-titled name, a film's
// edition, and, for an episode, its own title when the name carries one and
// its air date when it is a dated episode.
type nameParse struct {
	parsed         sdk.ParsedMedia
	alternateTitle string
	edition        string
	episodeTitle   string
	airDate        time.Time
}

// imageExtensions are the artwork files a library keeps beside its media
// ("season01-banner.jpg", "poster.png"): never a film or an episode.
var imageExtensions = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true, ".bmp": true, ".tbn": true,
}

// parseName is the path-only parse shared by Parse, the Media field parsers,
// MediaTitle and LocalHydration.
func parseName(path string) (nameParse, bool) {
	base := filepath.Base(path)
	if imageExtensions[asciiLower(filepath.Ext(base))] {
		return nameParse{}, false
	}
	name, edition := cutEditionTag(strings.TrimSuffix(base, filepath.Ext(base)))
	result, ok := parseStem(path, name)
	if ok && result.parsed.Class == "episode" {
		return result, true
	}
	// A refused stem parse (a bare "cd1" or "video") falls through: the stack
	// marker or the film folder may still supply the title.
	if stem, part, stacked := cutStackMarker(name); stacked {
		if partParse, partOK := stackedPart(path, stem, part); partOK {
			result = partParse
		}
	}
	var fromFolder bool
	if ok, fromFolder = filmFolderContext(path, &result.parsed); !ok {
		return nameParse{}, false
	}
	if result.parsed.VersionLabel == "" && result.parsed.Class == "movie" {
		result.parsed.VersionLabel = edition
	}
	if result.parsed.Class == "movie" {
		switch {
		case edition != "":
			result.edition = canonicalOrKeepEdition(edition)
		case result.parsed.VersionLabel != "":
			if e := extractEdition(result.parsed.VersionLabel); e != "" {
				result.edition = e
			} else if fromFolder {
				if _, folderEdition := cutEditionTag(filepath.Base(filepath.Dir(path))); folderEdition != "" {
					result.edition = canonicalOrKeepEdition(folderEdition)
				}
			}
		}
	}
	if result.parsed.Class == "movie" && result.parsed.Year > 0 {
		result.parsed.Title = cutFilmRegion(result.parsed.Title)
	}
	return result, true
}

// cutFilmRegion drops a parenthesised country qualifier from a film title
// ("Title (US)" -> "Title", CORE-2920). The year already tells the film
// apart, and a catalog entry rarely carries the qualifier, so keeping it
// scored the title below the auto-apply threshold. Only a country alias
// counts, and never when it would leave no title; any other bracket
// ("Crash (I)") stays.
func cutFilmRegion(title string) string {
	trimmed := strings.TrimSpace(title)
	open := strings.LastIndexByte(trimmed, '(')
	if open <= 0 || !strings.HasSuffix(trimmed, ")") {
		return title
	}
	if _, ok := regionAliases[strings.ToLower(strings.TrimSpace(trimmed[open+1:len(trimmed)-1]))]; !ok {
		return title
	}
	if base := strings.TrimSpace(trimmed[:open]); base != "" {
		return base
	}
	return title
}

// parseStem is the path-only parse of name, the file name without its
// extension and edition tag. path supplies the folder context.
func parseStem(path, name string) (nameParse, bool) {
	name = blankLeadingChecksums(removeProviderIDTags(stripSitePrefix(name)))
	lower := asciiLower(name)

	var parsed sdk.ParsedMedia

	// 1. Episode detection. cut marks where the title ends on the original-cased
	// string (the earliest of any episode/year/noise token start).
	cut := len(name)
	episode, isEpisode := findEpisode(lower)
	if !isEpisode {
		episode, isEpisode = findShorthandEpisode(lower)
	}
	if !isEpisode {
		episode, isEpisode = bareSeasonEpisode(path, lower)
	}
	if !isEpisode {
		episode, isEpisode = compactSeasonEpisode(path, lower)
	}
	if !isEpisode {
		episode, isEpisode = leadingEpisode(path, lower)
	}
	if !isEpisode {
		episode, isEpisode = seriesCodeEpisode(path, lower)
	}
	if !isEpisode {
		episode, isEpisode = seasonFolderNumberName(path, lower)
	}
	fromAbsolute := false
	if !isEpisode {
		episode, isEpisode = absoluteEpisode(path, name, lower)
		fromAbsolute = isEpisode
	}
	// An "Episode S.EE" code anywhere, or an episode word in a season folder
	// ("Episode 14"), is read when no other marker is, and otherwise only
	// against an absolute number, which may be part of the title: the first
	// of the two wins ("Naruto - 014 - Episode 1.14", "Show - Episode 14 -
	// 316"). A marker the parser already reads (XxYY, an air date) stands.
	dotted, hasDotted := dottedEpisode(lower)
	if !isEpisode || fromAbsolute {
		marked, hasMarked := dotted, hasDotted
		if !hasMarked {
			marked, hasMarked = seasonFolderEpisode(path, lower, true)
		}
		if hasMarked && (!isEpisode || marked.start < episode.start) {
			episode, isEpisode = marked, true
		}
	}
	if !isEpisode {
		// A bare "E10" or "08 seriya" in a season folder is read only when
		// nothing else is: it may be the series name ("E60 - 014").
		episode, isEpisode = seasonFolderEpisode(path, lower, false)
	}
	// The same episode restated right after it ("3x01 - Episode 3.01",
	// "Naruto - 014 - Episode 1.14") is no part of the episode title.
	if isEpisode && hasDotted && dotted.start >= episode.end && strings.Trim(lower[episode.end:dotted.start], " ._-") == "" &&
		(dotted.sequence == episode.sequence && dotted.index == episode.index || episode.absolute > 0 && dotted.index == episode.absolute) {
		episode.end = dotted.end
	}
	episodeCut := -1
	if isEpisode {
		parsed.Class = "episode"
		if episode.airDate.IsZero() {
			parsed.Sequence = episode.sequence
			parsed.Index = episode.index
			parsed.IndexEnd = episode.indexEnd
			parsed.AbsoluteOrdinal = episode.absolute
		}
		episodeCut = episode.start
		cut = episodeCut
	}

	// 2. Year (see findYear). The title ends at the year, or starts after a
	// leading parenthesized one ("(2000) Title").
	titleStart := 0
	if year := findYear(name, lower, episodeCut); year.found() && !episode.seriesYear {
		parsed.Year = year.year
		switch {
		case year.leading:
			titleStart = year.end
			if isEpisode && episodeNoiseOnly(lower, year.end, cut) || !isEpisode && sceneTagNoise(lower[year.end:]) {
				// "(2007) PROPER.[DEADBEEF]" has no title, and "(2007)
				// PROPER.1080p.S01E01" no series name of its own.
				cut = year.end
			}
		case year.start < cut:
			cut = year.start
			if !isEpisode {
				cut = titleStart + noiseBeforeYear(lower[titleStart:cut])
			}
		}
		if !isEpisode && !year.leading {
			parsed.VersionLabel = versionLabel(name, year.start)
		}
	}

	// A film with no year keeps a known version after " - ", as the naming
	// presets write it, so a rename and a fresh scan agree.
	if !isEpisode && parsed.Year == 0 && cut == len(name) && nearestLibraryFolder(filepath.Dir(path)) != "tv" {
		if at := strings.LastIndex(name, " - "); at > titleStart {
			label := strings.TrimSpace(name[at+len(" - "):])
			if isYearlessVersion(label) && len(label) <= sdk.MaxVersionLabelLen && sdk.ValidVersionLabel(label) {
				parsed.VersionLabel = label
				name, lower, cut = name[:at], lower[:at], at
			}
		}
	}

	// 3. Title-ending release noise. Only applied when neither an episode nor a
	// year cut was already found (cut still == len(name)): a noise WORD can
	// legitimately appear inside a real title ("Le Cercle Internal", "Extended
	// Family"), so once a year/episode token has already bounded the title, a
	// noise token elsewhere in the string must not truncate it further.
	if cut == len(name) {
		if noiseStart := firstNoiseToken(lower[titleStart:], true); noiseStart >= 0 {
			cut = titleStart + noiseStart
		}
		if checksum := reChecksum.FindStringIndex(lower[titleStart:cut]); checksum != nil {
			cut = titleStart + checksum[0]
		}
	}
	titleStart = min(titleStart, cut)

	// 4. Title cleanup: take everything before the cut, normalise separators.
	// For an episode this is the series name: a release-group bracket in front
	// of it is dropped, and a file that carries no series name of its own
	// ("S01E01 - Earthfall") takes the one of the folder above its season folder.
	// A film keeps a bracketed title ("[REC] 2") unless only a year-named
	// title follows it ("[Group] 2012 (2009)"). A checksum is never title text.
	rawTitle := reChecksum.ReplaceAllString(name[titleStart:cut], " ")
	if groups := len(reLeadingGroups.FindString(rawTitle)); isEpisode || isYearNumber(cleanTitle(rawTitle[groups:])) {
		rawTitle = rawTitle[groups:]
	}
	parsed.Title = cleanTitle(rawTitle)
	if isEpisode && parsed.Year == 0 && isYearNumber(parsed.Title) {
		// "Doctor Who (2005)/Season 01/2005.S01E01": a bare year as the whole
		// series name is the show folder's year when that folder carries it.
		if series, folderYear := seriesFromFolders(path); folderYear == atoi(parsed.Title) {
			parsed.Title, parsed.Year = series, folderYear
		}
	}
	if isEpisode && parsed.Title == "" {
		var folderYear int
		if parsed.Title, folderYear = seriesFromFolders(path); folderYear > 0 {
			parsed.Year = folderYear
		}
	} else if isEpisode {
		// A scene-style name drops what the show folder spells out ("Dogs
		// Behaving (Very) Badly", "The Office (US)", "The Office (2005)"):
		// the folder is the series as the owner named it, so it wins when the
		// file's series is that title with words left out (CORE-4050).
		if series, folderYear := seriesFromFolders(path); series != "" && folderSpellsSeries(series, folderYear, parsed.Title) {
			parsed.Title = series
			if parsed.Year == 0 {
				parsed.Year = folderYear
			}
		}
	}

	// 5. Class fallback: episode signals already set "episode"; otherwise any
	// useful parse (a year or a clean title) is a movie, unless the file sits
	// under a TV library folder. A file there is never a film: it keeps no
	// class, and a season-numbered extras label ("3.x Out Takes") keeps only
	// its label as the title.
	if parsed.Class == "" && (parsed.Year > 0 || parsed.Title != "") {
		if nearestLibraryFolder(filepath.Dir(path)) != "tv" {
			parsed.Class = "movie"
		} else if m := reSeasonExtra.FindStringSubmatchIndex(lower[:cut]); m != nil {
			parsed.Title = cleanTitle(name[m[4]:cut])
		}
	}

	// Return ok only when a non-empty Title survived cleanup.
	if parsed.Title == "" {
		return nameParse{}, false
	}
	var alternate string
	parsed.Title, alternate = splitAlternateTitle(parsed.Title)
	if !isEpisode {
		var filmEdition string
		if parsed.Class == "movie" {
			filmEdition = extractEdition(name[cut:])
		}
		return nameParse{parsed: parsed, alternateTitle: alternate, edition: filmEdition}, true
	}
	return nameParse{
		parsed:         parsed,
		alternateTitle: alternate,
		episodeTitle:   episodeTitle(name[episode.end:], lower[episode.end:]),
		airDate:        episode.airDate,
	}, true
}

// reEditionTag is the Plex/Jellyfin edition tag ("{edition-Director's Cut}")
// a film's file or folder name carries.
var reEditionTag = regexp.MustCompile(`(?i)\s*\{edition-([^{}]*)\}`)

// cutEditionTag removes every edition tag from name and returns the first
// one's label, or "" when it carries none or a label that breaks the SDK's
// VersionLabel contract.
func cutEditionTag(name string) (string, string) {
	m := reEditionTag.FindStringSubmatch(name)
	if m == nil {
		return name, ""
	}
	label := strings.TrimSpace(m[1])
	if len(label) > sdk.MaxVersionLabelLen || !sdk.ValidVersionLabel(label) {
		label = ""
	}
	return strings.TrimSpace(reEditionTag.ReplaceAllString(name, " ")), label
}

// canonicalOrKeepEdition normalizes a known common edition label to its
// canonical form and otherwise returns label unchanged.
func canonicalOrKeepEdition(label string) string {
	if e := extractEdition(label); e != "" {
		return e
	}
	return label
}

// extractEdition extracts a common film edition ("Director's Cut", "Extended",
// "Theatrical", "IMAX", "Unrated", "Remastered", "Final Cut") from s, returning
// the canonical edition name or "" when none is present.
func extractEdition(s string) string {
	lower := strings.ReplaceAll(strings.ToLower(s), "’", "'")
	words := strings.FieldsFunc(lower, func(r rune) bool {
		return r != '\'' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for i := 0; i < len(words); i++ {
		if i+1 < len(words) {
			if (words[i] == "director's" || words[i] == "directors") && words[i+1] == "cut" {
				return "Director's Cut"
			}
			if words[i] == "final" && words[i+1] == "cut" {
				return "Final Cut"
			}
		}
		if i+2 < len(words) && words[i] == "director" && words[i+1] == "s" && words[i+2] == "cut" {
			return "Director's Cut"
		}
		switch words[i] {
		case "extended":
			return "Extended"
		case "theatrical":
			return "Theatrical"
		case "imax":
			return "IMAX"
		case "unrated":
			return "Unrated"
		case "remastered":
			return "Remastered"
		}
	}
	return ""
}

// reStackMarker is a stacked-part marker ending a film's file name: "cd1",
// "Disc 2", "dvd1", "pt1", "Part.2", optionally in brackets, after a
// separator or as the whole name.
var reStackMarker = regexp.MustCompile(`(?i)(?:^|[ ._-]+)[\[(]?(cd|dvd|disc|disk|part|pt)[ ._-]?([1-9][0-9]?)[\])]?$`)

// cutStackMarker splits name into the stem before a trailing stacked-part
// marker and the part number. word reports a "part" or "pt" marker, which
// a title can end in ("Harry Potter and the Deathly Hallows Part 1").
func cutStackMarker(name string) (stem string, part stackPart, ok bool) {
	m := reStackMarker.FindStringSubmatchIndex(name)
	if m == nil {
		return "", stackPart{}, false
	}
	word := asciiLower(name[m[2]:m[3]])
	return name[:m[0]], stackPart{number: atoi(name[m[4]:m[5]]), word: word == "part" || word == "pt"}, true
}

// stackPart is a stacked-part marker: the part number and whether the
// marker was the word "part" or "pt".
type stackPart struct {
	number int
	word   bool
}

// stackedPart parses stem, a film's file name without its stacked-part
// marker, into one part of the film: PartGroup the folder it sits in, Index
// its part number. A "part" marker is read as a stack only when the title it
// follows is bounded, by a year in the name or by the film's folder naming
// the same title; otherwise it stays title text. A stem that parses as an
// episode is not a film part.
func stackedPart(path, stem string, part stackPart) (nameParse, bool) {
	result, ok := parseStem(path, stem)
	if !ok {
		result = nameParse{}
	}
	if result.parsed.Class == "episode" || result.parsed.Title == "" && strings.Trim(stem, " ._-") != "" ||
		nearestLibraryFolder(filepath.Dir(path)) == "tv" {
		return nameParse{}, false
	}
	if part.word && result.parsed.Year == 0 {
		folderTitle, _, folderOK := filmFolder(path)
		if !folderOK || normalizeTitle(folderTitle) != normalizeTitle(result.parsed.Title) {
			return nameParse{}, false
		}
	}
	result.parsed.PartGroup = filepath.Clean(filepath.Dir(path))
	result.parsed.Index = part.number
	return result, true
}

// extraFolders are the folder names whose files are a film's extras
// (Plex/Kodi/Jellyfin conventions, as Core detects them): never the film.
var extraFolders = map[string]bool{
	"extras": true, "featurettes": true, "trailers": true, "interviews": true, "shorts": true,
	"behind the scenes": true, "deleted scenes": true, "scenes": true, "other": true,
}

// genericFilmNames are file names that name no film ("video.mkv",
// "movie.mp4"): the film's folder names it.
var genericFilmNames = map[string]bool{
	"video": true, "movie": true, "film": true, "main": true, "feature": true, "main feature": true,
}

// filmFolder returns the title, year and edition label of the film folder
// path sits in ("Heat (1995) {edition-Extended}/…"). ok is false when that
// folder carries no year, sits under a TV library folder, or is a library,
// season or extras folder: none of those names one film.
func filmFolder(path string) (title string, year int, ok bool) {
	dir := filepath.Dir(path)
	lower := asciiLower(filepath.Base(dir))
	if nearestLibraryFolder(dir) == "tv" || isSeasonFolder(dir) || tvFolders[lower] || filmFolders[lower] || extraFolders[lower] {
		return "", 0, false
	}
	folder, _ := cutEditionTag(filepath.Base(dir))
	title, year = seriesFromFolder(folder)
	return title, year, title != "" && year > 0
}

// filmFolderContext fills a film parse from the film folder the file sits
// in: a file named for no film ("video.mkv", a bare "cd1") takes the
// folder's title, and a file named for the folder's film takes its year,
// title spelling and edition. Any other file keeps its own parse: a folder
// can hold more than one film. It reports whether parsed now has a title and
// whether the folder was confirmed to name the same film.
func filmFolderContext(path string, parsed *sdk.ParsedMedia) (hasTitle, fromFolder bool) {
	if parsed.Class == "episode" {
		return parsed.Title != "", false
	}
	title, year, ok := filmFolder(path)
	if !ok {
		return parsed.Title != "", false
	}
	generic := parsed.Title == "" || genericFilmNames[asciiLower(parsed.Title)]
	if !generic && (normalizeTitle(parsed.Title) != normalizeTitle(title) || parsed.Year != 0 && parsed.Year != year) {
		return parsed.Title != "", false
	}
	if generic && parsed.Year != 0 && parsed.Year != year {
		return parsed.Title != "", false
	}
	parsed.Title, parsed.Year, parsed.Class = title, year, "movie"
	if parsed.VersionLabel == "" {
		_, parsed.VersionLabel = cutEditionTag(filepath.Base(filepath.Dir(path)))
	}
	return true, true
}

// alternateTitleBars separate the two titles of a dual-titled name. A file
// name cannot hold "/", so the slash of "Голубая волна / Blue Crush" is
// written on disk as a bar or a full-width slash or bar.
const alternateTitleBars = "|／｜"

// alternateTitleParens are the parentheses, ASCII and full-width, that can
// hold the second title of a dual-titled name.
const alternateTitleParens = "()（）"

// splitAlternateTitle splits a dual-titled name into the title to search by
// and the alternate title (CORE-2703). The two titles are split by one
// alternateTitleBars rune ("Голубая волна | Blue Crush"), or the second is in
// parentheses at the end of the first ("О мышах и людях (Of Mice and Men)").
// When one title is in Latin script only and the other in another script
// only, the Latin one is the title. Any other title stays whole, with no
// alternate.
func splitAlternateTitle(title string) (string, string) {
	if i := strings.IndexAny(title, alternateTitleBars); i >= 0 {
		_, size := utf8.DecodeRuneInString(title[i:])
		a, b := cleanTitle(title[:i]), cleanTitle(title[i+size:])
		if strings.ContainsAny(a+b, alternateTitleBars) {
			return title, "" // three titles or more
		}
		return latinTitleFirst(title, a, b)
	}
	last, size := utf8.DecodeLastRuneInString(title)
	opener := "("
	if last == '）' {
		opener = "（"
	} else if last != ')' {
		return title, ""
	}
	inner := title[:len(title)-size]
	open := strings.LastIndex(inner, opener)
	if open <= 0 {
		return title, ""
	}
	// Nested or unmatched parentheses, or a region or edition qualifier
	// ("Офис (US)", "Бразилия (Director's Cut)"), are no second title.
	if strings.ContainsAny(inner[:open]+inner[open+len(opener):], alternateTitleParens) {
		return title, ""
	}
	a, b := cleanTitle(inner[:open]), cleanTitle(inner[open+len(opener):])
	if isTitleQualifier(b) {
		return title, ""
	}
	return latinTitleFirst(title, a, b)
}

// latinTitleFirst returns the Latin one of the two titles a and b and the
// other, or title whole when they are not one title in Latin script only and
// one in another script only.
func latinTitleFirst(title, a, b string) (string, string) {
	switch {
	case latinOnly(a) && otherScriptOnly(b):
		return a, b
	case latinOnly(b) && otherScriptOnly(a):
		return b, a
	}
	return title, ""
}

// editionWords end an edition qualifier ("Director's Cut", "Limited
// Edition", "4K Remastered").
var editionWords = map[string]bool{"cut": true, "edition": true, "version": true, "remaster": true, "remastered": true}

// versionPhrases are the release labels read on a film with no year, besides
// editionTags and resolutions. With no year, nothing else separates a label
// from a subtitle ("Spider-Man - Homecoming"), so no other text is taken.
var versionPhrases = map[string]bool{
	"director's cut": true, "directors cut": true, "final cut": true,
	"theatrical": true, "theatrical cut": true, "extended cut": true, "extended edition": true,
	"special edition": true, "anniversary edition": true, "collector's edition": true,
	"collectors edition": true, "ultimate edition": true,
	"criterion": true, "criterion collection": true, "open matte": true,
	"remaster": true, "restored": true, "black and white": true, "fan edit": true,
	"hybrid": true, "4k": true, "uhd": true,
}

// reOrdinal is the count before an anniversary edition ("25th").
var reOrdinal = regexp.MustCompile(`^\d+(?:st|nd|rd|th)$`)

// isYearlessVersion reports whether the whole of label is made of release
// labels ("Criterion", "4K Remaster", "Unrated Director's Cut").
func isYearlessVersion(label string) bool {
	words := strings.Fields(strings.ReplaceAll(asciiLower(label), "’", "'"))
	for i := 0; i < len(words); {
		if reOrdinal.MatchString(words[i]) && i+1 < len(words) && words[i+1] == "anniversary" {
			i++
		}
		n := len(words) - i
		for ; n > 0; n-- {
			phrase := strings.Join(words[i:i+n], " ")
			if versionPhrases[phrase] || editionTags[phrase] || reResolution.MatchString(phrase) {
				break
			}
		}
		if n == 0 {
			return false
		}
		i += n
	}
	return len(words) > 0
}

// isTitleQualifier reports whether s, the text in parentheses at the end of
// a title, is a qualifier rather than a title: a code of up to three capital
// letters ("US", "DE"), a release word ("Extended"), or an edition ending in
// an editionWords word. A title ending in one of those words ("In the Cut")
// is taken for an edition too.
func isTitleQualifier(s string) bool {
	if s != "" && len(s) <= 3 && strings.IndexFunc(s, func(r rune) bool { return r < 'A' || r > 'Z' }) < 0 {
		return true
	}
	lower := strings.ToLower(strings.ReplaceAll(s, "’", "'"))
	if _, ok := releaseWords[lower]; ok {
		return true
	}
	// A word is a run of letters, digits and apostrophes ("4K-Remastered"
	// ends in "remastered").
	words := strings.FieldsFunc(lower, func(r rune) bool {
		return r != '\'' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	return len(words) > 0 && editionWords[words[len(words)-1]]
}

// letterScripts reports whether s has a Latin letter and whether it has a
// letter of another script. Letters common to all scripts, such as the
// modifier apostrophe of "LʼAvventura" or the Japanese long-vowel mark, are
// neither.
func letterScripts(s string) (latin, other bool) {
	for _, r := range s {
		switch {
		case !unicode.IsLetter(r) || unicode.In(r, unicode.Common, unicode.Inherited):
		case unicode.Is(unicode.Latin, r):
			latin = true
		default:
			other = true
		}
	}
	return latin, other
}

// latinOnly reports whether s has Latin letters and no letter of another
// script.
func latinOnly(s string) bool {
	latin, other := letterScripts(s)
	return latin && !other
}

// otherScriptOnly reports whether s has letters of a script other than Latin
// and no Latin letter.
func otherScriptOnly(s string) bool {
	latin, other := letterScripts(s)
	return other && !latin
}

// episodeToken is one recognised season/episode marker: its byte span in the
// name and the ordinals it carries, or the air date of a dated episode (which
// carries no ordinals).
type episodeToken struct {
	start, end      int
	sequence        string
	index, indexEnd int
	// absolute is the absolute episode number of an absolute-numbered
	// episode, which then has no sequence; 0 otherwise.
	absolute int
	airDate  time.Time
	// seriesYear reports that the series name ends in a bare year ("Space
	// 1999 0001"), which is then no release year.
	seriesYear bool
}

// findEpisode locates an unambiguous season/episode marker in the
// ASCII-folded name. The forms are tried in order: SxxEyy, "season X episode
// Y" in any of its languages, then TxxEyy.
func findEpisode(lower string) (episodeToken, bool) {
	if m := reSeasonEpisode.FindStringSubmatchIndex(lower); m != nil {
		if g := reGluedResolution.FindStringSubmatchIndex(lower[m[4]:]); g != nil && m[4]+g[3] < m[5] {
			m[1], m[5] = m[4]+g[3], m[4]+g[3]
		}
		token := episodeToken{start: m[0], end: m[1], sequence: numericText(lower[m[2]:m[3]]), index: atoi(lower[m[4]:m[5]])}
		last, end := episodeChain(lower, token.end, reEpisodeChainLink, token.sequence)
		token.end = end
		token.indexEnd = rangeEnd(token.index, last)
		return absoluteIfLong(token), true
	}
	if m := reSeasonEpisodeWords.FindStringSubmatchIndex(lower); m != nil {
		sequence := numericText(lower[m[4]:m[5]])
		token := episodeToken{start: m[2], end: m[3], sequence: sequence, index: packedEpisode(lower[m[6]:m[7]], lower[m[8]:m[9]], lower[m[4]:m[5]])}
		return absoluteIfLong(token), true
	}
	if m := reTemporadaEpisode.FindStringSubmatchIndex(lower); m != nil {
		token := episodeToken{start: m[2], end: m[3], sequence: numericText(lower[m[4]:m[5]]), index: atoi(lower[m[6]:m[7]])}
		last, end := episodeChain(lower, token.end, reTemporadaChainLink, token.sequence)
		token.end = end
		token.indexEnd = rangeEnd(token.index, last)
		return token, true
	}
	return episodeToken{}, false
}

// findShorthandEpisode locates an XxYY code, then an air date: markers a
// marker led by an episode word may precede (parseName).
func findShorthandEpisode(lower string) (episodeToken, bool) {
	if m := firstSeasonX(lower); m != nil {
		token := episodeToken{start: m[0], end: m[1], sequence: numericText(lower[m[2]:m[3]]), index: atoi(lower[m[4]:m[5]])}
		last, end := episodeChain(lower, token.end, reSeasonXChainLink, token.sequence)
		token.end = end
		token.indexEnd = rangeEnd(token.index, last)
		return token, true
	}
	return findAirDate(lower)
}

// firstSeasonX returns the first XxYY match that is no audio channel layout
// count ("AC3 5.1x2+2.0x3" reads as no season code).
func firstSeasonX(lower string) []int {
	for _, m := range reSeasonX.FindAllStringSubmatchIndex(lower, -1) {
		if !reAudioLayoutBefore.MatchString(lower[:m[0]]) {
			return m
		}
	}
	return nil
}

// packedEpisode returns the episode number digits name after an episode
// word. "Cap" packs the season in front of a two-digit episode ("Cap.209":
// season 2, episode 9; "Cap.1002": season 10, episode 2); when the digits
// open with season, as written or unpadded ("Temp.02 Cap.0209"), the episode
// is the last two.
func packedEpisode(word, digits, season string) int {
	for _, s := range []string{season, numericText(season)} {
		if word == "cap" && len(digits) == len(s)+2 && strings.HasPrefix(digits, s) {
			return atoi(digits[len(s):])
		}
	}
	return atoi(digits)
}

// dottedEpisode reads the first "Episode S.EE" code ("Episode 1.22")
// anywhere. A bit depth after it ("Episode.1.10-bit") is no episode number.
func dottedEpisode(lower string) (episodeToken, bool) {
	for _, m := range reEpisodeDotted.FindAllStringSubmatchIndex(lower, -1) {
		if !isBitDepth(lower[m[6]:m[7]], lower[m[7]:]) {
			return episodeToken{start: m[2], end: m[3], sequence: numericText(lower[m[4]:m[5]]), index: atoi(lower[m[6]:m[7]])}, true
		}
	}
	return episodeToken{}, false
}

// isBitDepth reports that an "Episode S.EE" code's episode digits are a
// bit depth: 8, 10, 12, 16, 24 or 32 followed by "bit" ("Episode.1.10-bit",
// "Episode.1.24-bit.FLAC"), with nothing between; an episode title that starts
// with "Bits" follows any other number or a revision ("1.16v2.Bit.by.Bit").
func isBitDepth(digits, rest string) bool {
	switch atoi(digits) {
	case 8, 10, 12, 16, 24, 32:
		return reBitDepth.MatchString(rest)
	}
	return false
}

// seasonFolderEpisode reads an episode number with no season of its own
// ("Ep 14", "E10", "08 seriya") in a season folder, whose season it takes
// (0 for "Specials"). Elsewhere a lone episode word or "E10" can be a film
// title, so it is not read. wordsOnly skips the bare "E10" and "08 seriya".
func seasonFolderEpisode(path, lower string, wordsOnly bool) (episodeToken, bool) {
	season, inSeasonFolder := seasonFolderNumber(path)
	if !inSeasonFolder {
		return episodeToken{}, false
	}
	re := reEpisodeOnly
	if wordsOnly {
		re = reEpisodeWord
	}
	m := re.FindStringSubmatchIndex(lower)
	if m == nil || !episodeContext(path, lower, cleanTitle(lower[:m[2]]), formBareCode) {
		return episodeToken{}, false
	}
	var index int
	switch {
	case m[4] >= 0:
		index = packedEpisode(lower[m[4]:m[5]], lower[m[6]:m[7]], strconv.Itoa(season))
	case m[8] >= 0:
		index = atoi(lower[m[8]:m[9]])
	default:
		index = atoi(lower[m[10]:m[11]])
	}
	if index == 0 {
		return episodeToken{}, false
	}
	return absoluteIfLong(episodeToken{start: m[2], end: m[3], sequence: strconv.Itoa(season), index: index}), true
}

// seasonFolderNumberName reads a name that is only an episode number ("01")
// in a season folder as that episode of the folder's season; the series
// comes from the folder above. Elsewhere a bare number is a film title ("1917").
func seasonFolderNumberName(path, lower string) (episodeToken, bool) {
	season, inSeasonFolder := seasonFolderNumber(path)
	if !inSeasonFolder || len(lower) > 3 || strings.Trim(lower, "0123456789") != "" || !episodeContext(path, lower, "", formBareCode) {
		return episodeToken{}, false
	}
	index := atoi(lower)
	if index == 0 {
		return episodeToken{}, false
	}
	return episodeToken{start: 0, end: len(lower), sequence: strconv.Itoa(season), index: index}, true
}

// absoluteIfLong reads an episode number past three digits, after a season
// word or in a season folder, as the absolute number: a season's episodes run
// to 999 ("One Piece Temporada 1 Episodio 1071").
func absoluteIfLong(token episodeToken) episodeToken {
	if token.index > 999 {
		token.sequence, token.absolute = "", token.index
	}
	return token
}

// bareSeasonEpisode reads a season-by-episode code with a bare "e" ("1e01")
// when the path gives episode context. A code that follows a number and a
// dot is a channel layout ("DD5.1e01"), not a season. The code carries its own
// season, so it stands in a season folder that names another one; only
// "Specials" overrides it (season 0).
func bareSeasonEpisode(path, lower string) (episodeToken, bool) {
	for _, m := range reSeasonE.FindAllStringSubmatchIndex(lower, -1) {
		if start := m[2]; start >= 2 && lower[start-1] == '.' && lower[start-2] >= '0' && lower[start-2] <= '9' {
			continue
		}
		if !episodeContext(path, lower, cleanTitle(lower[:m[2]]), formBareCode) {
			return episodeToken{}, false
		}
		sequence := numericText(lower[m[2]:m[3]])
		if isSpecialsFolder(path) {
			sequence = "0"
		}
		return episodeToken{start: m[2], end: m[5], sequence: sequence, index: atoi(lower[m[4]:m[5]])}, true
	}
	return episodeToken{}, false
}

// compactSeasonEpisode reads a compact "S0101" code (season 1, episode 1)
// only with folder context: a season folder, a TV library folder, or a show
// folder named for the series in front of the code. A checksum bracket alone
// is not enough ("Agent S0101 [ABCD1234]" stays a film). Like the bare-e
// code it carries its own season; only "Specials" overrides it (season 0).
func compactSeasonEpisode(path, lower string) (episodeToken, bool) {
	m := reCompactSeason.FindStringSubmatchIndex(lower)
	if m == nil {
		return episodeToken{}, false
	}
	start := m[2] - 1 // the "s"
	// The series in front of the code is normalized as a show folder's name
	// is, so a year in both ("Show (2007)/Show.(2007).S0101") still matches,
	// and a leading release-group bracket is not part of it.
	prefix := lower[:start]
	series, _ := seriesFromFolder(prefix[len(reLeadingGroups.FindString(prefix)):])
	if !episodeContext(path, lower, series, formCompactCode) {
		return episodeToken{}, false
	}
	sequence := numericText(lower[m[2]:m[3]])
	if isSpecialsFolder(path) {
		sequence = "0"
	}
	index := atoi(lower[m[4]:m[5]])
	if index == 0 {
		return episodeToken{}, false
	}
	return episodeToken{start: start, end: m[5], sequence: sequence, index: index}, true
}

// leadingEpisode reads a leading "season episode" number pair ("3 01 From
// Hell") when path sits in a season folder of that season, in "Specials"
// (season 0), or in a show folder under a TV library folder. Elsewhere two
// leading numbers are as likely a film title ("3 10 to Yuma"), so they are not
// read.
func leadingEpisode(path, lower string) (episodeToken, bool) {
	m := reLeadingNumbers.FindStringSubmatchIndex(lower)
	if m == nil {
		return episodeToken{}, false
	}
	number, inSeasonFolder := seasonFolderNumber(path)
	sequence := numericText(lower[m[2]:m[3]])
	switch {
	case !inSeasonFolder && showFolder(path) != "":
		// A show folder under a TV library folder holds no films.
	case !inSeasonFolder:
		return episodeToken{}, false
	case isSpecialsFolder(path):
		sequence = "0"
	case number != atoi(sequence):
		return episodeToken{}, false
	}
	return episodeToken{start: 0, end: m[5], sequence: sequence, index: atoi(lower[m[4]:m[5]])}, true
}

// seasonFolderNumber reports whether path sits in a season folder and that
// folder's season number, 0 for "Specials".
func seasonFolderNumber(path string) (int, bool) {
	dir := filepath.Dir(path)
	m := reSeasonFolder.FindStringSubmatch(asciiLower(filepath.Base(dir)))
	if m == nil || (m[1] != "" && nearestLibraryFolder(dir) != "tv") {
		return 0, false
	}
	return atoi(m[2] + m[3]), true
}

// showFolder returns the name of the folder path sits in when that folder is
// a show folder: it is not a season folder or a library folder itself, and
// the nearest library folder above it names a TV library ("/tv/The Simpsons/
// …"). It returns "" otherwise.
func showFolder(path string) string {
	dir := filepath.Dir(path)
	folder := filepath.Base(dir)
	lower := asciiLower(folder)
	if isSeasonFolder(dir) || tvFolders[lower] || filmFolders[lower] {
		return ""
	}
	if nearestLibraryFolder(filepath.Dir(dir)) != "tv" {
		return ""
	}
	return folder
}

// reSeriesCodeDigits is a three- or four-digit season-and-episode code
// ("2001": season 20, episode 01) that ends the name or a token, so a
// resolution glued to the name ("sherlock1080p") is not one.
var reSeriesCodeDigits = regexp.MustCompile(`^(\d{1,2})(\d{2})(?:$|[^a-z0-9])`)

// resolutionDigits are the line counts a bare resolution names: never a
// season-and-episode code glued to a series name.
var resolutionDigits = map[string]bool{"480": true, "576": true, "720": true, "1080": true, "2160": true}

// seriesCodeEpisode reads a season-and-episode code glued to the series name
// ("aaf-simpsons2001" in "The Simpsons"): the show folder's name, folded to
// letters and digits with a leading "The" optional, followed by the code. It
// is read only in a show folder under a TV library folder, whose name must be
// in the file's; the folder's year glued to the name ("doctorwho2005") is not
// a code. The token starts at the beginning of the name, so a release
// group in front of the series name stays out of the title, which then comes
// from the folder.
func seriesCodeEpisode(path, lower string) (episodeToken, bool) {
	series, year := seriesFromFolder(showFolder(path))
	if series == "" {
		return episodeToken{}, false
	}
	key := foldAlnum(asciiLower(series))
	var keys []string
	if len(key) >= 3 {
		keys = append(keys, key)
	}
	if trimmed := strings.TrimPrefix(key, "the"); trimmed != key && len(trimmed) >= 3 {
		keys = append(keys, trimmed)
	}
	if year > 0 {
		// The year may be part of the glued series name ("space1999101").
		for _, k := range keys {
			keys = append(keys, k+strconv.Itoa(year))
		}
	}
	for _, key := range keys {
		for from := 0; ; {
			at := strings.Index(lower[from:], key)
			if at < 0 {
				break
			}
			end := from + at + len(key)
			if m := reSeriesCodeDigits.FindStringSubmatchIndex(lower[end:]); m != nil && !resolutionDigits[lower[end:end+m[5]]] &&
				(year == 0 || lower[end:end+m[5]] != strconv.Itoa(year)) {
				index := atoi(lower[end+m[4] : end+m[5]])
				if index > 0 {
					return episodeToken{start: 0, end: end + m[5], sequence: numericText(lower[end+m[2] : end+m[3]]), index: index}, true
				}
			}
			from = end
		}
	}
	return episodeToken{}, false
}

// foldAlnum keeps only the ASCII letters and digits of s.
func foldAlnum(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 128 && isASCIIAlnum(byte(r)) {
			return r
		}
		return -1
	}, s)
}

// isSeasonFolder reports whether dir is a season folder. The form with a
// series name in front of the season word ("Sherlock Series 3") counts only
// under a TV library folder: elsewhere it is as likely a film collection
// ("Movies/Anthology Series 3").
func isSeasonFolder(dir string) bool {
	_, ok := seasonFolderNumber(filepath.Join(dir, "x"))
	return ok
}

// isSpecialsFolder reports whether path sits in a "Specials" season folder.
func isSpecialsFolder(path string) bool {
	return asciiLower(filepath.Base(filepath.Dir(path))) == "specials"
}

// cameraPrefixes are the stems cameras and phones number their clips with
// ("VID_0001", "DSC_0012", "DJI_0001"): never a series name.
var cameraPrefixes = map[string]bool{
	"vid": true, "img": true, "dsc": true, "dscf": true, "dscn": true, "mov": true,
	"mvi": true, "gopr": true, "gp": true, "pxl": true, "dji": true, "sam": true,
	"cimg": true, "imgp": true,
}

// tvFolders name a folder that holds series, and filmFolders one that holds
// films. The nearest such folder above a file says which it is.
var (
	tvFolders = map[string]bool{
		"tv": true, "tv shows": true, "television": true, "shows": true, "series": true, "anime": true,
	}
	filmFolders = map[string]bool{"movies": true, "movie": true, "films": true, "film": true}
)

// weakForm is the shape of a weak episode marker, which sets how much
// context it needs.
type weakForm int

const (
	// formBareCode is a bare-e season/episode code ("1e01").
	formBareCode weakForm = iota
	// formNumbered is a four-digit number after a space, dot or dash
	// ("Show 0001").
	formNumbered
	// formUnderscored is a four-digit number after an underscore
	// ("Wedding_0002"): the counter a camera or a home video carries as often
	// as an episode number.
	formUnderscored
	// formDashed is a two- to four-digit number after " - " ("Naruto - 001",
	// "One Piece - 1071"), the anime release form.
	formDashed
	// formDashedYear is formDashed after a series name with a year ("Hunter x
	// Hunter (2011) - 12"). It has the shape of a film's version label ("Heat
	// (1995) - 1080"), and a film's own folder bears the same name, so a show
	// folder named like the series is no context for it.
	formDashedYear
	// formCompactCode is a compact season-and-episode code ("S0101"): only a
	// folder gives it context, never a checksum bracket.
	formCompactCode
)

// episodeContext reports whether path carries evidence beyond the bare
// numbers in its name that it is an episode of series. lower is the whole
// ASCII-folded name, release noise included. A film library folder
// ("Movies") as the nearest library folder above the file rules out all
// context, a season folder below it included. The evidence, strongest first:
//
//   - a season folder;
//   - the nearest library folder above the file being a TV folder ("TV",
//     "Anime");
//   - a CRC32 checksum bracket anywhere in the file name, one parseName
//     blanked included, or a release-group bracket in front of the anime
//     " - 001" form;
//   - a show folder named for series, except for an underscored counter and
//     a dashed number after a series name with a year.
//
// A camera clip stem is never a series. The weak episode forms are read only
// with this context, because a film or a home video can end on the same
// digits ("Agent 0011", "Wedding_0002").
func episodeContext(path, lower, series string, form weakForm) bool {
	if cameraPrefixes[asciiLower(series)] {
		return false
	}
	dir := filepath.Dir(path)
	library := nearestLibraryFolder(dir)
	if library == "film" {
		return false
	}
	if _, inSeasonFolder := seasonFolderNumber(path); inSeasonFolder {
		return true
	}
	switch {
	case library == "tv", form != formCompactCode && reChecksum.MatchString(filepath.Base(path)):
		return true
	case (form == formDashed || form == formDashedYear) && (reLeadingGroups.MatchString(lower) || reSiteGroup.MatchString(filepath.Base(path))):
		return true
	case form == formUnderscored || form == formDashedYear || series == "":
		return false
	}
	folder, _ := seriesFromFolder(filepath.Base(dir))
	// A folder named for the series with its year ("Space_1999") matches a
	// series name that keeps the year.
	return strings.EqualFold(folder, series) || strings.EqualFold(cleanTitle(removeProviderIDTags(filepath.Base(dir))), series)
}

// nearestLibraryFolder returns "tv" or "film" for the nearest folder above dir
// that names a TV or a film library, or "" when none does.
func nearestLibraryFolder(dir string) string {
	folders := strings.Split(filepath.ToSlash(dir), "/")
	for i := len(folders) - 1; i >= 0; i-- {
		switch name := asciiLower(folders[i]); {
		case tvFolders[name]:
			return "tv"
		case filmFolders[name]:
			return "film"
		}
	}
	return ""
}

// findAbsoluteEpisode reads an absolute episode number in title, the part of
// path's name before any year or release noise, and lowerTitle, its
// ASCII-folded copy. lower is the whole folded name, whose release-group
// brackets count as context although the title stops before them. The number must
// follow a series name of its own, and path must give episode context.
// absoluteEpisode reads an absolute episode number in name, the file name
// without its extension, and lower, its ASCII-folded copy. It runs before the
// year is read, on the name up to its release noise, so a year in the series
// name ("Show (2011) - 12") or in the episode title ("Show - 12 - Class of
// 1999") leaves the number readable.
func absoluteEpisode(path, name, lower string) (episodeToken, bool) {
	cut := len(name)
	if noiseStart := firstNoiseToken(lower, true); noiseStart >= 0 {
		cut = noiseStart
	}
	if checksum := reChecksum.FindStringIndex(lower[:cut]); checksum != nil {
		cut = checksum[0]
	}
	token, ok := findAbsoluteEpisode(path, name[:cut], lower[:cut], lower)
	if token.sequence == "" {
		token.absolute = token.index
	}
	return token, ok
}

func findAbsoluteEpisode(path, title, lowerTitle, lower string) (episodeToken, bool) {
	m := reAbsoluteEpisode.FindStringSubmatchIndex(lowerTitle)
	// A dashed four-digit number in the year range is a year ("Show - 2015"),
	// and an episode number may follow it ("Show - 2011 - 12").
	for m != nil && m[6] >= 0 && isYearNumber(lowerTitle[m[6]:m[7]]) {
		yearEnd := m[7]
		// The episode number must follow the year directly, not sit in
		// later metadata ("Show - 2011 - [Disc - 12]").
		if m = reAbsoluteEpisode.FindStringSubmatchIndex(lowerTitle[yearEnd:]); m != nil && m[0] > 0 {
			m = nil
		}
		for i := range m {
			if m[i] >= 0 {
				m[i] += yearEnd
			}
		}
	}
	indexEnd := 0
	if rm := reAbsoluteRange.FindStringSubmatchIndex(lowerTitle); rm != nil {
		first, last := atoi(lowerTitle[rm[2]:rm[3]]), atoi(lowerTitle[rm[4]:rm[5]])
		if last > first && last-first <= 4 {
			m = []int{rm[0], rm[1], -1, -1, -1, -1, rm[2], rm[3]}
			indexEnd = last
		}
	}
	if m == nil {
		return episodeToken{}, false
	}
	series := title[:m[0]]
	series = series[len(reLeadingGroups.FindString(series)):]
	year := findYear(series, asciiLower(series), -1)
	form, digits := formDashed, m[6:8]
	if m[4] >= 0 {
		form, digits = formNumbered, m[4:6]
		if lowerTitle[m[2]] == '_' {
			form = formUnderscored
		}
	}
	seriesYear := false
	if year.found() && !year.leading {
		switch {
		case form == formDashed:
			form = formDashedYear
		case endsInBareYear(series):
			// "Space 1999 0001": a bare year right before the number names
			// the series, whichever year the series name holds first.
			seriesYear = true
		default:
			// After any other year only the dashed anime form reads as an
			// episode.
			return episodeToken{}, false
		}
	}
	if !seriesYear {
		series = year.title(series)
	}
	series = cleanTitle(series)
	if series == "" || !episodeContext(path, lower, series, form) {
		return episodeToken{}, false
	}
	index := atoi(lowerTitle[digits[0]:digits[1]])
	if index == 0 {
		return episodeToken{}, false
	}
	token := episodeToken{start: m[0], end: m[1], index: index, indexEnd: indexEnd, seriesYear: seriesYear}
	// "Kingdom 3rd Season - 02" is season 3, episode 2: the season marker leaves
	// the series name and the number is relative to that season.
	if form == formDashed && !seriesYear {
		if sm := reSeasonSuffix.FindStringSubmatchIndex(lowerTitle[:m[0]]); sm != nil && cleanTitle(title[:sm[0]]) != "" {
			for g := 1; g <= 4; g++ {
				if sm[2*g] >= 0 {
					token.sequence = strconv.Itoa(atoi(lowerTitle[sm[2*g]:sm[2*g+1]]))
				}
			}
			token.start = sm[0]
		}
	}
	return token, true
}

// endsInBareYear reports whether series, the text before an absolute number,
// ends in a bare year after title text ("Class of 1999 II 2001 ",
// "Space:1999 "). A year that ends a run of years ("Fringe 2008-2013",
// "Fringe 2008–2013") is not one.
func endsInBareYear(series string) bool {
	trimmed := strings.TrimRight(series, " ._-")
	if !endsInYearWord(trimmed) {
		return false
	}
	before := trimmed[:len(trimmed)-4]
	if r, _ := utf8.DecodeLastRuneInString(before); r == '(' || before == "" {
		return false
	}
	if endsInYearWord(strings.TrimRight(before, " ._-–—")) {
		return false
	}
	return hasTitleText(before)
}

// endsInYearWord reports whether s ends in a year number that no letter or
// digit runs into ("X2000" and "Café1999" do not), the word boundary findYear
// uses.
func endsInYearWord(s string) bool {
	return len(s) >= 4 && isYearNumber(s[len(s)-4:]) && yearBounded(s, len(s)-4, len(s))
}

// yearBounded reports whether s[start:end], a run of digits, is a word of its
// own: no letter, digit or combining mark of any script touches it ("Café1999"
// holds no year).
func yearBounded(s string, start, end int) bool {
	before, _ := utf8.DecodeLastRuneInString(s[:start])
	after, _ := utf8.DecodeRuneInString(s[end:])
	return !isWordRune(before) && !isWordRune(after)
}

// isWordRune reports whether r is a letter, digit or combining mark.
func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}

// findAirDate locates the first calendar-valid air date in the ASCII-folded
// name. A date-shaped token that is no real day ("2023-02-30") is skipped.
func findAirDate(lower string) (episodeToken, bool) {
	for _, m := range reAirDate.FindAllStringSubmatchIndex(lower, -1) {
		year, month, day := atoi(lower[m[2]:m[3]]), atoi(lower[m[4]:m[5]]), atoi(lower[m[6]:m[7]])
		date := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
		if date.Year() == year && int(date.Month()) == month && date.Day() == day {
			return episodeToken{start: m[2], end: m[7], airDate: date}, true
		}
	}
	return episodeToken{}, false
}

// episodeChain reads the further episode tokens of a multi-episode file
// ("S01E01E02", "S01E01-E02-E03", "S01E01-S01E02", or with reSeasonXChainLink
// "1x01-1x02-1x03") starting at pos, the end of the first one; link matches one
// token and captures its season (empty when not repeated) and episode number.
// It returns the last episode number of the chain (0 when there is none) and
// the offset the chain ends at. A chain with a token naming a season other
// than sequence ("S01E01-S02E03") spans seasons, so it reports no range, but
// its tokens still end at the returned offset and stay out of the episode
// title. A link must end on a word boundary, so a title word that merely
// starts like one ("E20th") is not eaten.
func episodeChain(lower string, pos int, link *regexp.Regexp, sequence string) (int, int) {
	last, end, crossesSeason := 0, pos, false
	for {
		m := link.FindStringSubmatchIndex(lower[pos:])
		if m == nil {
			if crossesSeason {
				return 0, end
			}
			return last, end
		}
		if m[2] >= 0 && numericText(lower[pos+m[2]:pos+m[3]]) != sequence {
			crossesSeason = true
		}
		pos += m[1]
		if pos == len(lower) || !isASCIIAlnum(lower[pos]) {
			last, end = atoi(lower[pos-(m[5]-m[4]):pos]), pos
		}
	}
}

// rangeEnd is the IndexEnd of an episode range first..last: last when it is a
// real range end, 0 (no range) otherwise.
func rangeEnd(first, last int) int {
	if last > first {
		return last
	}
	return 0
}

// episodeTitle extracts the episode's own title from the text after the
// episode token: everything up to the first tag bracket or release-noise
// token, cleaned like a title. tail and lowerTail are the same span of the
// name and of its ASCII-folded copy.
func episodeTitle(tail, lowerTail string) string {
	end := len(tail)
	if bracket := strings.IndexAny(tail, "[{"); bracket >= 0 {
		end = bracket
	}
	if noiseStart := firstNoiseToken(lowerTail[:end], false); noiseStart >= 0 {
		end = noiseStart
	}
	return cleanTitle(tail[:end])
}

// seriesFromFolders returns the series name and year an episode's folders
// carry: the folder above path's season folder ("Pioneer One (2010)/Season
// 01/…"), or, when that is a library folder, the series name in front of the
// season word ("TV/Sherlock Series 3/…"); else the show folder path sits in
// under a TV library folder ("TV/The Simpsons/…"). It returns ("", 0)
// otherwise: the parent of a loose file elsewhere is as likely a library root
// as a series.
func seriesFromFolders(path string) (string, int) {
	seasonDir := filepath.Dir(path)
	if m := reSeasonFolder.FindStringSubmatchIndex(asciiLower(filepath.Base(seasonDir))); m != nil && (m[2] < 0 || nearestLibraryFolder(seasonDir) == "tv") {
		above := filepath.Base(filepath.Dir(seasonDir))
		if lower := asciiLower(above); m[2] >= 0 && (tvFolders[lower] || filmFolders[lower]) {
			return seriesFromFolder(filepath.Base(seasonDir)[m[2]:m[3]])
		}
		return seriesFromFolder(above)
	}
	return seriesFromFolder(showFolder(path))
}

// seriesFromFolder returns the series name and year a show folder's name
// carries ("Pioneer One (2010)"), or ("", 0) when it names none.
func seriesFromFolder(folder string) (string, int) {
	series := removeProviderIDTags(folder)
	if series == "." || series == string(filepath.Separator) || strings.ContainsRune(series, filepath.Separator) {
		return "", 0
	}
	// A checksum is never the title, so it neither hides a year-shaped title
	// ("[DEADBEEF] 1923") nor follows a scene tag that would be one.
	series = blankChecksums(series)
	lower := asciiLower(series)
	year := findYear(series, lower, -1)
	if year.leading && sceneTagNoise(lower[year.end:]) {
		return "", 0 // "(2007) PROPER.[DEADBEEF].1080p" names no series
	}
	title := cleanTitle(year.title(series))
	if title == "" {
		return "", 0
	}
	return title, year.year
}

func providerIDHints(path string) (map[string]string, sdk.ParseHintSource) {
	var merged map[string]string
	for _, nfoPath := range nfoSidecarsFor(path) {
		hint, ok := parseNFOFile(nfoPath)
		if !ok {
			continue
		}
		for k, v := range nfoProviderIDs(hint) {
			if merged == nil {
				merged = make(map[string]string)
			}
			if _, exists := merged[k]; !exists {
				merged[k] = v
			}
		}
	}
	if len(merged) > 0 {
		return merged, sdk.ParseHintSourceNFO
	}
	if ids := filenameProviderIDs(path); len(ids) > 0 {
		return ids, sdk.ParseHintSourceFilename
	}
	return nil, sdk.ParseHintSourceNone
}

func nfoProviderIDs(hint mediaimport.ParseHint) map[string]string {
	ids := make(map[string]string)
	for _, externalID := range hint.ExternalIDs {
		if !sdk.ValidProviderIDKey(externalID.Source) {
			continue
		}
		if _, exists := ids[externalID.Source]; !exists {
			ids[externalID.Source] = externalID.ID
		}
	}
	return ids
}

func filenameProviderIDs(path string) map[string]string {
	ids := make(map[string]string)
	for current := filepath.Clean(path); ; current = filepath.Dir(current) {
		component := filepath.Base(current)
		for _, tag := range providerIDTags {
			if _, exists := ids[tag.provider]; exists {
				continue
			}
			if id := providerIDTagValue(tag.pattern, component); id != "" {
				ids[tag.provider] = id
			}
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
	}
	return ids
}

func providerIDTagValue(pattern *regexp.Regexp, component string) string {
	match := pattern.FindStringSubmatch(component)
	if len(match) < 2 {
		return ""
	}
	for _, value := range match[1:] {
		if value != "" {
			return value
		}
	}
	return ""
}

func removeProviderIDTags(name string) string {
	for _, tag := range providerIDTags {
		name = tag.pattern.ReplaceAllString(name, " ")
	}
	return name
}

// yearToken is the release year read from a name: the year, the byte span of
// its token (parentheses included), and whether it leads the name. The title
// of a name is the text before its year, or the text after a leading one.
type yearToken struct {
	year, start, end int
	leading          bool
}

// found reports whether the name carries a release year.
func (y yearToken) found() bool { return y.year > 0 }

// title returns the part of s, the name y was read from, that holds the title.
func (y yearToken) title(s string) string {
	switch {
	case !y.found():
		return s
	case y.leading:
		return s[y.end:]
	default:
		return s[:y.start]
	}
}

// findYear reads the release year of a name. Years from 1900 to 2099 count,
// except a resolution (2160p, 1080i), a token inside the leading release-group
// brackets, and a token at or after episodeCut (part of an SxxEyy match). A
// parenthesized year with title text before it wins ("1917 (2019)");
// otherwise a parenthesized year with none before it leads the name ("(2000)
// Title"), unless only release noise follows it, when it ends the bracketed
// title before it ("[REC] (2007) 1080p"). Otherwise the year is the first standalone one with title text
// before it that is not directly followed by another year: "2012.2009" and
// "Blade.Runner.2049.2017" keep their first number as title text, and a lone
// leading year ("2012") is no year at all. A tight rising range ("Fringe
// 2008-2013") is a run of years, not a title number: its first year is the
// year. When no standalone year has title text before it, one after only
// release-group brackets is the year ("[REC].2007").
func findYear(name, lower string, episodeCut int) yearToken {
	groupsEnd := len(reLeadingGroups.FindString(name))
	var candidates []yearToken
	var parens []bool
	// An underscore bounds a year like a space ("Heat_1995_1080p").
	for _, m := range reYear.FindAllStringSubmatchIndex(strings.ReplaceAll(lower, "_", " "), -1) {
		digitsStart, digitsEnd := m[2], m[3]
		year := atoi(lower[digitsStart:digitsEnd])
		if year < 1900 || year > 2099 || digitsStart < groupsEnd || !yearBounded(lower, digitsStart, digitsEnd) {
			continue
		}
		if digitsEnd < len(lower) {
			if c := lower[digitsEnd]; c == 'p' || c == 'i' {
				continue
			}
		}
		if episodeCut >= 0 && digitsStart >= episodeCut {
			continue
		}
		opened := m[0] < digitsStart
		closed := m[1] > digitsEnd
		if opened && !closed {
			// A parenthesis that does not pair ("(2001 A Space Odyssey) 1968")
			// is title text, not a parenthesized year.
			continue
		}
		paren := opened
		start := digitsStart
		if paren {
			start = m[0]
		}
		candidates = append(candidates, yearToken{year: year, start: start, end: m[1]})
		parens = append(parens, paren)
	}
	end := len(name)
	if episodeCut >= 0 {
		end = episodeCut
	}
	leading := yearToken{}
	for i, c := range candidates {
		if !parens[i] {
			continue
		}
		if hasTitleText(name[:c.start]) {
			return c
		}
		if !leading.found() {
			leading = c
			// "[REC] (2007) 1080p": with only noise after it, the year ends the
			// bracketed title before it rather than leading the name.
			leading.leading = cleanTitle(name[:c.start]) == "" || !onlyNoiseAfter(name, lower, c.end, end)
		}
	}
	if leading.found() {
		return leading
	}
	bracketed := yearToken{}
	for i, c := range candidates {
		if i > 0 && !parens[i] && name[candidates[i-1].end:c.start] == "-" && c.year > candidates[i-1].year {
			continue // the later year of a range ("2008-2013")
		}
		if i+1 < len(candidates) && !parens[i+1] {
			next := candidates[i+1]
			between := name[c.end:next.start]
			if onlySeparators(between) && (between != "-" || next.year <= c.year) {
				continue
			}
		}
		// After a title bar, a year starts the second title ("Космическая
		// одиссея | 2001 A Space Odyssey 1968"), so the title text before
		// it is only that after the bar.
		if hasTitleTextAfterBar(name[:c.start]) {
			return c
		}
		if !bracketed.found() && groupsEnd > 0 && episodeCut < 0 {
			// An episode drops its leading brackets, so they are never its title.
			bracketed = c
		}
	}
	return bracketed
}

// onlyNoiseAfter reports whether name[start:end], the text after a leading
// year, holds no title: nothing, or release noise from its first word on
// ("PROPER.1080p"); a checksum is not a title. Noise is read against the
// whole rest of the name, so a release word that is the title ("ReMastered
// S01E01", "DV [DEADBEEF]") stays a title, but a scene tag before only
// checksums ("PROPER.[DEADBEEF]", not "Proper Uncut [DEADBEEF]") is noise.
func onlyNoiseAfter(name, lower string, start, end int) bool {
	if cleanTitle(reChecksum.ReplaceAllString(lower[min(start, end):end], "")) == "" {
		return true
	}
	if span := lower[start:end]; opensWithSceneTag(span) {
		return sceneTagNoise(span) // "Proper Uncut" is a title, "PROPER.1080p" is not
	}
	noise := firstNoiseToken(lower[start:], false)
	return noise >= 0 && cleanTitle(name[start:start+noise]) == ""
}

// sceneTags are the release words only a scene release uses, never a title.
var sceneTags = map[string]bool{"proper": true, "repack": true, "rerip": true}

// sceneTagNoise reports whether lower, the ASCII-folded text after a year, is
// a scene tag that only checksums and release noise follow, up to a release
// group hyphenated onto the last tag ("PROPER.[DEADBEEF].1080p",
// "PROPER.REPACK.H.264-GRP"). A release word that can be a title ("Proper Uncut"), or
// any other word after the noise ("PROPER.1080p.Story"), keeps the tag a title.
func sceneTagNoise(lower string) bool {
	if !opensWithSceneTag(lower) {
		return false
	}
	rest := blankChecksums(lower)
	tokens := tokenSpans(rest)
	if n := len(tokens); n > 2 && tokens[n-2][1] == tokens[n-1][0]-1 && rest[tokens[n-2][1]] == '-' &&
		!joinedNoise(rest[tokens[n-2][0]:tokens[n-2][1]], rest[tokens[n-1][0]:tokens[n-1][1]]) {
		tokens = tokens[:n-1] // "-GRP", but "WEB-DL" is one tag
	}
	words := make([]string, len(tokens))
	for i, span := range tokens {
		words[i] = rest[span[0]:span[1]]
	}
	i := 1
	for i < len(words) && sceneTags[words[i]] {
		i++ // "PROPER.REPACK.1080p"
	}
	if i < len(words) && !isTag(words[i:]) {
		return false
	}
	for i < len(words) {
		if !sceneTags[words[i]] && !endsTitle(words[i:]) {
			return false
		}
		if i+1 < len(words) && joinedNoise(words[i], words[i+1]) {
			i++ // one tag split in two ("H.264")
		}
		i++
	}
	return true
}

// opensWithSceneTag reports whether lower's first word, checksums aside, is a
// scene tag.
func opensWithSceneTag(lower string) bool {
	rest := blankChecksums(lower)
	words := tokenSpans(rest)
	return len(words) > 0 && sceneTags[rest[words[0][0]:words[0][1]]]
}

// blankLeadingChecksums blanks the checksum brackets that open name, before or
// after its leading parenthesized year, keeping its width: a checksum is neither a
// release group nor the title, so "[DEADBEEF] 1923" is the film 1923,
// "[DEADBEEF] [REC] 2" the film [REC] 2, "(2007) [DEADBEEF] Zodiac" the film
// Zodiac and "[DEADBEEF] Naruto - 001" an episode of Naruto.
func blankLeadingChecksums(name string) string {
	n := len(reLeadingChecksums.FindString(name))
	if n > 0 && n < len(name) && name[n] == '-' && name[n-1] == ']' {
		return name // "[DEADBEEF]-YIFY": a group, not a title, follows
	}
	return blankChecksums(name[:n]) + name[n:]
}

// episodeNoiseOnly reports whether lower[start:end], the text between a
// leading year and an episode marker, is release noise throughout, so the
// episode has no series name of its own: "PROPER.1080p", "DD5.1" and
// "1080p.WEB-DL-GRP" are, but "[1080p] Fringe" names Fringe. Words are read
// against the rest of the name, so a release word before the marker
// ("ReMastered") stays the series name, and a run of release words that
// holds no tag ("Proper Uncut") does too. A checksum is not a word.
func episodeNoiseOnly(lower string, start, end int) bool {
	span := blankChecksums(lower[start:end])
	tokens := tokenSpans(span)
	words := make([]string, 0, len(tokens)+2)
	for _, t := range tokens {
		words = append(words, span[t[0]:t[1]])
	}
	for _, t := range tokenSpans(lower[end:]) {
		words = append(words, lower[end+t[0]:end+t[1]])
	}
	tagged := false
	for i := 0; i < len(tokens); i++ {
		word, joined := words[i], i > 0 && tokens[i-1][1] == tokens[i][0]-1
		switch {
		case sceneTags[word]:
		case endsTitle(words[i:]):
			tagged = tagged || isTag(words[i:])
			if i+1 < len(tokens) && tokens[i+1][0] == tokens[i][1]+1 && strings.IndexByte("-.", span[tokens[i][1]]) >= 0 && joinedNoise(word, words[i+1]) {
				i++ // one tag split in two ("WEB-DL", "H.264")
			}
		case joined && span[tokens[i][0]-1] == '.' && isChannelCount(words[i-1], word):
			// the channel count of an audio tag ("DD5.1")
		case joined && span[tokens[i][0]-1] == '-' && i == len(tokens)-1 && tagged:
			// a release group hyphenated onto the last tag ("WEB-DL-GRP")
		default:
			return false
		}
	}
	return true
}

// isChannelCount reports whether word is the single digit after the dot of
// the audio tag before it ("DD5.1", "DDP5.1"), not of a resolution or a title.
func isChannelCount(tag, word string) bool {
	return len(word) == 1 && word[0] >= '0' && word[0] <= '9' && releaseNoise[tag] && tag[len(tag)-1] >= '0' && tag[len(tag)-1] <= '9'
}

// blankChecksums replaces each checksum bracket in s with spaces of its width.
func blankChecksums(s string) string {
	return reChecksum.ReplaceAllStringFunc(s, func(c string) string { return strings.Repeat(" ", len(c)) })
}

// hasTitleTextAfterBar is hasTitleText for the text after the last
// alternateTitleBars rune of s, when it has one. Brackets after a bar are
// title text ("Репортаж | [REC] 2007"), not a leading release group; a
// checksum is never title text.
func hasTitleTextAfterBar(s string) bool {
	i := strings.LastIndexAny(s, alternateTitleBars)
	if i < 0 {
		return hasTitleText(s)
	}
	_, size := utf8.DecodeRuneInString(s[i:])
	return cleanTitle(reChecksum.ReplaceAllString(s[i+size:], " ")) != ""
}

// hasTitleText reports whether s, the text before a year, holds any title:
// anything that survives title cleanup outside the leading release-group
// brackets ("$", not "–").
func hasTitleText(s string) bool {
	return cleanTitle(s[len(reLeadingGroups.FindString(s)):]) != ""
}

// isYearNumber reports whether s is a four-digit number from 1900 to 2099.
func isYearNumber(s string) bool {
	if len(s) != 4 || strings.IndexFunc(s, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
		return false
	}
	year := atoi(s)
	return year >= 1900 && year <= 2099
}

// onlySeparators reports whether s, the text between two years, is only
// spaces, dots, underscores and hyphens.
func onlySeparators(s string) bool {
	return strings.Trim(s, " ._-") == ""
}

// reNotVersion matches a " - <label>" suffix, lowercased with spaces, dots,
// underscores and hyphens removed, that names something other than a version
// of the title: a stacked part of one long file (cd1, part 2, disc1) or an
// extra, singular or plural and optionally numbered (trailer 2, Deleted
// Scenes, Behind the Scenes, Making Of, Bloopers).
var reNotVersion = regexp.MustCompile(`^(?:(?:cd|dvd|part|pt|disc|disk)\d+|(?:trailer|sample|featurette|behindthescene|deleted|deletedscene|interview|scene|short|clip|extra|other|blooper|outtake|gagreel|makingof|teaser|bonus)s?\d*)$`)

// notVersionKey folds a label to the form reNotVersion matches.
func notVersionKey(label string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case ' ', '.', '_', '-':
			return -1
		}
		return r
	}, asciiLower(label))
}

// versionLabel reads the version label of a movie named in the
// `Title (Year) - <label>` convention ("Heat (1995) - 1080p", "Heat (1995) -
// [Director's Cut]"): the text after a parenthesized year and a spaced hyphen,
// one layer of enclosing brackets dropped, bounded to sdk.MaxVersionLabelLen.
// It returns "" when the name does not follow the convention, when the suffix
// names a stacked part or an extra, or when the label breaks the SDK contract.
// A dotted release name ("Heat.1995.1080p.BluRay") carries no label: its tail
// is release noise, not a version the operator named.
func versionLabel(name string, yearStart int) string {
	const parenYearLen = len("(1995)")
	if yearStart < 0 || yearStart+parenYearLen > len(name) || name[yearStart] != '(' || name[yearStart+parenYearLen-1] != ')' {
		return ""
	}
	rest := name[yearStart+parenYearLen:]
	trimmed := strings.TrimLeft(rest, " ")
	if len(trimmed) == len(rest) || !strings.HasPrefix(trimmed, "- ") {
		return ""
	}
	label := strings.TrimSpace(trimmed[len("- "):])
	if len(label) >= 2 && (label[0] == '[' && label[len(label)-1] == ']' || label[0] == '(' && label[len(label)-1] == ')') {
		label = strings.TrimSpace(label[1 : len(label)-1])
	}
	if len(label) > sdk.MaxVersionLabelLen {
		cut := sdk.MaxVersionLabelLen
		for cut > 0 && !utf8.RuneStart(label[cut]) {
			cut--
		}
		label = strings.TrimSpace(label[:cut])
	}
	if label == "" || reNotVersion.MatchString(notVersionKey(label)) || !sdk.ValidVersionLabel(label) {
		return ""
	}
	return label
}

// editionTags and languageTags are the release words that a year ends a
// film title after, set in front of it ("Jurassic.World.Dominion.EXTENDED.2022",
// "Jagten.NORDiC.2012"). Scene tags that are also words
// ("Le.Cercle.Internal.2020") stay title text there. Only an edition tag
// makes a DC after it the Director's Cut ("Unrated.DC") (CORE-2704).
var (
	editionTags  = map[string]bool{"extended": true, "unrated": true, "uncut": true, "remastered": true, "imax": true}
	languageTags = map[string]bool{"nordic": true, "ita": true, "eng": true}
)

// noiseBeforeYear returns where the film title in lower, the text before its
// year, ends: before a trailing run of edition words, language tags and
// release tags ("Dominion.EXTENDED.2022", "Heat.EXTENDED.WEB-DL.1995"), with
// a DC right after an edition word ("Unrated.DC.1994"), or at the end of
// lower. The first word always stays ("Extended.2020"). Words that would
// leave the title ending in a joining mark stay too, though the tags after
// them do not ("Bigger, Longer & Uncut [1080p] (1999)", "Пленка | Uncut (1997)").
func noiseBeforeYear(lower string) int {
	tokens := tokenSpans(lower)
	end, wordsEnd, afterTag := len(lower), -1, false
	for i := len(tokens) - 1; i > 0; i-- {
		word := lower[tokens[i][0]:tokens[i][1]]
		prev := lower[tokens[i-1][0]:tokens[i-1][1]]
		joined := i > 1 && strings.Trim(lower[tokens[i-1][1]:tokens[i][0]], ".-") == ""
		switch {
		case joined && (joinedNoise(prev, word) || isChannelCount(prev, word)):
			i-- // "web-dl", "h.264", "dd5.1"
			afterTag = true
		case isTag([]string{word}):
			afterTag = true
		case editionTags[word] || languageTags[word] || word == "dc" && i > 1 && editionTags[prev]:
			if wordsEnd < 0 || afterTag || strings.ContainsAny(lower[tokens[i][1]:end], "[(") {
				wordsEnd = end // the end of the first run of words after the title
			}
			afterTag = false
		default:
			i = 0
			continue
		}
		end = tokens[i][0]
	}
	if wordsEnd >= 0 && endsInJoiningMark(strings.TrimRight(lower[:end], " ._-([{")) {
		return wordsEnd
	}
	return end
}

// endsInJoiningMark reports whether s ends in a mark that joins it to more
// title text ("Bigger, Longer &", "Пленка ｜"), not one a title can end with
// ("Airplane!").
func endsInJoiningMark(s string) bool {
	r, _ := utf8.DecodeLastRuneInString(s)
	return strings.ContainsRune("&,|+/:;｜／", r)
}

// soloNoise are releaseNoise tags read only as one token: split in two they
// are title words ("True French Cinema").
var soloNoise = map[string]bool{"truefrench": true, "subfrench": true}

// joinedNoise reports whether a and b are one releaseNoise tag split in two
// ("WEB-DL", "H.264").
func joinedNoise(a, b string) bool {
	return releaseNoise[a+b] && !soloNoise[a+b]
}

// stripSitePrefix drops a torrent site's name from the front of name
// ("www.Torrenting.com - Anatomy Of A Fall (2023)"), unless nothing follows it.
func stripSitePrefix(name string) string {
	if n := len(reSitePrefix.FindString(name)); n > 0 && n < len(name) {
		return name[n:]
	}
	return name
}

// firstNoiseToken returns the start index in lower of the first token that
// ends a title as release noise, or -1. A release group hyphenated onto a
// last release word ("Movie.PROPER-GRP") is not a title word, so it is left
// out of the words endsTitle looks ahead over. A name of two hyphenated words
// ("Uncut-Gems") keeps both: the first cannot end a title it would empty.
// With keepFirstWord, a release word that is also an ordinary word never ends
// the title at its first token either, so a film named "Atmos" or "DV" keeps
// its name; an episode title passes false, because the episode token already
// names the file and "S03E08.DV.2160p" has no title of its own.
func firstNoiseToken(lower string, keepFirstWord bool) int {
	tokens := tokenSpans(lower)
	if n := len(tokens); n > 2 && trailingGroup(lower, tokens[n-2], tokens[n-1]) {
		tokens = tokens[:n-1]
	}
	words := make([]string, len(tokens))
	for i, span := range tokens {
		words[i] = lower[span[0]:span[1]]
	}
	for i := range words {
		if i == 0 && keepFirstWord && !isTag(words) {
			continue
		}
		if endsTitle(words[i:]) {
			return tokens[i][0]
		}
	}
	return -1
}

// trailingGroup reports whether last is a release group hyphenated directly
// onto prev, a release word ("PROPER-GRP"); a group that is itself a tag
// ("Movie-1080p"), or the second half of one ("WEB-DL"), stays a word
// endsTitle can see.
func trailingGroup(lower string, prev, last [2]int) bool {
	if prev[1] != last[0]-1 || lower[prev[1]] != '-' {
		return false
	}
	group, word := lower[last[0]:last[1]], lower[prev[0]:prev[1]]
	if reResolution.MatchString(group) || releaseNoise[group] || joinedNoise(word, group) {
		return false // "Movie-1080p", "Movie.WEB-DL"
	}
	_, isWord := releaseWords[word]
	return isWord
}

// endsTitle reports whether words[0] is release noise, given the words after
// it. A resolution or a releaseNoise tag always is, alone or joined with the
// next word ("web-dl", "h.264"). A releaseWords word mapped to true is noise
// in front of more release noise or as the last word; one mapped to false
// needs a releaseNoise tag after it, because a title often runs straight into
// a resolution ("Charlotte's.Web.1080p"). Said twice in a row
// ("The.Web.WEB-DL") the first is a title word.
func endsTitle(words []string) bool {
	if isTag(words) {
		return true
	}
	word := words[0]
	endsName, isWord := releaseWords[word]
	if !isWord {
		return false
	}
	if len(words) == 1 {
		return endsName
	}
	if words[1] == word {
		return false
	}
	if endsName {
		rest := words[1:]
		if editionTags[word] && rest[0] == "dc" { // "Unrated.DC.VostFR": the Director's Cut
			if len(rest) == 1 {
				return true
			}
			rest = rest[1:]
		}
		return endsTitle(rest)
	}
	return tagFollows(words[1:])
}

// isTag reports whether words[0] is a resolution or a releaseNoise tag, alone
// or joined with the next word ("web-dl", "h.264"): never a title word.
func isTag(words []string) bool {
	word := words[0]
	return reResolution.MatchString(word) || releaseNoise[word] ||
		len(words) > 1 && joinedNoise(word, words[1])
}

// tagFollows reports whether words open with a releaseNoise tag, possibly
// after other release words. A resolution stops the look-ahead: a title runs
// straight into one, and the codec after it ("Charlotte's.Web.1080p.x264")
// says nothing about the word before.
func tagFollows(words []string) bool {
	for i, word := range words {
		if releaseNoise[word] || i+1 < len(words) && joinedNoise(word, words[i+1]) {
			return true
		}
		if _, isWord := releaseWords[word]; !isWord {
			return false
		}
	}
	return false
}

// tokenSpans splits a lower-cased name into word tokens, as [start, end) byte
// spans, on the separators cleanTitle normalises (`.`, `_`, space, `-`) and on
// brackets, so a tag in "[1080p]" or "(WEB-DL)" is seen as a token.
func tokenSpans(lower string) [][2]int {
	var spans [][2]int
	start := -1
	for i := 0; i <= len(lower); i++ {
		if i < len(lower) && !strings.ContainsRune("._ -[](){}", rune(lower[i])) {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 {
			spans = append(spans, [2]int{start, i})
			start = -1
		}
	}
	return spans
}

// cleanTitle turns a raw title fragment into a display title: `.`/`_` → spaces,
// whitespace collapsed, and the separators and unbalanced brackets a cut leaves
// dangling at either end trimmed ("Pioneer One - " → "Pioneer One").
func cleanTitle(raw string) string {
	replaced := strings.NewReplacer(".", " ", "_", " ").Replace(raw)
	title := strings.Join(strings.Fields(replaced), " ")
	title = strings.TrimLeft(title, " -–—,:;)]}")
	return strings.TrimRight(title, " -–—,:;([{")
}

func isASCIIAlnum(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9'
}

// asciiLower lower-cases only the ASCII letters of s, byte for byte, so every
// byte offset in the result maps to the same offset in s. The episode/year/
// noise patterns matched against the folded copy are all ASCII, so this is
// sufficient — and unlike strings.ToLower it can never change the byte length
// (some Unicode case mappings do: U+023A "Ⱥ" folds to the 3-byte U+2C65 "ⱥ",
// U+212A "K" to the 1-byte "k"), which would let a match index found on the
// folded copy drift off the original string: a grown fold panics the
// name[:cut] title slice, a shrunken one silently truncates the title.
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c - 'A' + 'a'
		}
	}
	return string(b)
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func numericText(s string) string {
	return strconv.Itoa(atoi(s))
}

// maxFolderExtraWords bounds how many words a show folder and the file's
// series name may differ by and still be read as one series.
const maxFolderExtraWords = 2

// reBracketedWords finds the bracketed parts of a folder name ("(Very)").
var reBracketedWords = regexp.MustCompile(`[(\[]([^()\[\]]*)[)\]]`)

// folderSpellsSeries reports whether folder, a show folder's series name
// (folderYear its year, 0 when it has none), names the same series as file,
// the series name in the file's own name, so the folder's spelling should
// win. Words compare as the scorer compares titles. It holds when:
//
//   - the file's words appear in the folder in order and every folder word
//     the file lacks is bracketed inside the folder name ("Dogs.Behaving.Badly"
//     in "Dogs Behaving (Very) Badly") or is a bracketed country code at its
//     end ("The Office (US)"); any other extra ("Friends Complete Series",
//     "Naruto (Dub)", "Friends [1080p]") is a collection or a note;
//   - the folder's words, not only a country code, appear in the file in
//     order and every extra file word is a release tag in front of the series
//     ("gi6-yellowstone") or a country code the folder's year makes redundant
//     ("yellowstone.us" in "Yellowstone (2018)"). Any other extra word keeps
//     the file's name: it is a spin-off ("Fear.the.Walking.Dead" in "The
//     Walking Dead"), a word of the title ("The.Simpsons" in "Simpsons") or a
//     country that tells versions apart ("The.Office.UK" in "The Office").
func folderSpellsSeries(folder string, folderYear int, file string) bool {
	f, s := strings.Fields(normalizeTitle(folder)), strings.Fields(normalizeTitle(file))
	if len(f) == 0 || len(s) == 0 {
		return false
	}
	if len(f) >= len(s) {
		if len(f)-len(s) > maxFolderExtraWords {
			return false
		}
		at := subsequence(s, f)
		if at == nil {
			return false
		}
		bracketed := map[string]bool{}
		for _, m := range reBracketedWords.FindAllStringSubmatchIndex(folder, -1) {
			words := strings.Fields(normalizeTitle(folder[m[2]:m[3]]))
			// A trailing bracket is a note ("(Dub)", "[1080p]", "(BBC)")
			// unless it is a country code; one inside the name is a word of it.
			trailing := strings.TrimSpace(folder[m[1]:]) == ""
			if trailing && slices.ContainsFunc(words, func(w string) bool {
				_, region := regionAliases[w]
				return !region
			}) {
				continue
			}
			for _, w := range words {
				bracketed[w] = true
			}
		}
		for i, w := range f {
			if !slices.Contains(at, i) && !bracketed[w] {
				return false
			}
		}
		return true
	}
	if len(s)-len(f) > maxFolderExtraWords || !slices.ContainsFunc(f, func(w string) bool {
		_, region := regionAliases[w]
		return !region
	}) {
		return false
	}
	at := subsequence(f, s)
	if at == nil {
		return false
	}
	for i, w := range s {
		if slices.Contains(at, i) {
			continue
		}
		_, region := regionAliases[w]
		datedRegion := region && folderYear > 0
		leadingTag := i < at[0] && releaseTag(w)
		if !datedRegion && !leadingTag {
			return false
		}
	}
	return true
}

// releaseTag reports whether w reads as a release group's tag ("gi6"): letters
// and digits together, which a title word rarely is.
func releaseTag(w string) bool {
	return strings.ContainsFunc(w, unicode.IsLetter) && strings.ContainsFunc(w, unicode.IsDigit)
}

// subsequence returns the positions in long where short's words appear in
// order, or nil when they do not all appear.
func subsequence(short, long []string) []int {
	at := make([]int, 0, len(short))
	for i, w := range long {
		if len(at) < len(short) && w == short[len(at)] {
			at = append(at, i)
		}
	}
	if len(at) < len(short) {
		return nil
	}
	return at
}
