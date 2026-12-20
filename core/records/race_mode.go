package records

import (
	"fmt"

	"mkw-server/common"
)

const RaceModeLen = 0x28

// RaceMode contains game-mode specific data. At time of writing, RaceMode is not well
// understood and can't be parsed/validated. This placeholder definition is requried for
// subsequent records to be parsed.
type RaceMode struct {
	data [RaceModeLen]byte
}

func ParseRaceMode(data []byte) (*RaceMode, error) {
	if len(data) != RaceModeLen {
		return nil, fmt.Errorf("size mismatch (%d != %d)", len(data), RaceModeLen)
	}

	return &RaceMode{
		data: [RaceModeLen]byte(data),
	}, nil
}

// mkw-server trims the length of RaceMode depending on the game mode to reduce the replay file
// size. In VS mode, 0xa bytes are used for one local player and 0xf for two local players, so we
// only need to store that much. TODO: Maybe expand this to live packets too?
const ReplayRaceModeVSOnePlayerLen = 0xa
const ReplayRaceModeVSTwoPlayerLen = 0xf

// TODO: Trim RaceMode records when the game mode is battle if possible.
const ReplayRaceModeBattleLen = 0x28

func CalcRaceModeLen(gameMode common.GameMode, localPlayerCount int) int {
	if gameMode.IsBattle() {
		return ReplayRaceModeBattleLen
	}

	// Implied race mode is VS.
	if localPlayerCount == 1 {
		return ReplayRaceModeVSOnePlayerLen
	} else if localPlayerCount == 2 {
		return ReplayRaceModeVSTwoPlayerLen
	}
	// invalid
	return 0
}

func (r *RaceMode) ReplayToBytes(recordLen int) ([]byte, error) {
	if recordLen <= 0 || recordLen > len(r.data) {
		return nil, fmt.Errorf("invalid RaceMode length %d", recordLen)
	}

	return r.data[:recordLen], nil
}
