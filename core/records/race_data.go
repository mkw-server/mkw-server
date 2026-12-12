package records

import "fmt"

const RaceDataLen = 0x40

type RaceData struct {
	data [RaceDataLen]byte
}

func ParseRaceData(data []byte) (*RaceData, error) {
	if len(data) != RaceDataLen {
		return nil, fmt.Errorf("size mismatch (%d != %d)", len(data), RaceDataLen)
	}

	return &RaceData{
		data: [RaceDataLen]byte(data),
	}, nil
}

func (r *RaceData) ReplayToBytes() []byte {
	return r.data[:]
}
