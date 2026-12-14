package records

import (
	"fmt"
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
// size. In VS mode, only the first 0xf bytes of 0x28 are used, so we only need to store that much.
// TODO: We can also check for the sender's local player count to further optimize the record
// length. If the sender has one local player, only 10 bytes are used. If the sender has two, 15
// bytes are used.
// TODO: Maybe expand this to live packets too?
const ReplayRaceModeVSLen = 0xf

// TODO: Trim RaceMode records when the game mode is battle if possible.
const ReplayRaceModeBattleLen = 0x28

func (r *RaceMode) ReplayToBytes(recordLen int) ([]byte, error) {
	if recordLen <= 0 || recordLen > len(r.data) {
		return nil, fmt.Errorf("invalid RaceMode length %d", recordLen)
	}

	return r.data[:recordLen], nil
}
