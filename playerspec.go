package filmtv

import sdk "github.com/beamfall/plugin-sdk"

// playerSpecs declares how the player presents a film or an episode
// (ADR-0246): the video host preset, with scrubbing, intro and credits
// markers and the next-episode card. It selects every play.
func playerSpecs() []sdk.PlayerSpec {
	return []sdk.PlayerSpec{{
		SchemaVersion:        sdk.PlayerSpecSchemaVersion,
		ID:                   "video",
		Extends:              "video",
		RequiredCapabilities: []string{},
	}}
}
