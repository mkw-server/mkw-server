package records

import (
	"bytes"
	"fmt"
)

// Event record length varies and comes from the header.
const EventMinLen = 0x18
const EventMaxLen = 0xf8

type Event struct {
	data []byte
}

func ParseEvent(data []byte) (*Event, error) {
	if len(data) < EventMinLen || len(data) > EventMaxLen {
		return nil, fmt.Errorf("size %d not in [%d, %d]", len(data), EventMinLen, EventMaxLen)
	}

	return &Event{
		data: bytes.Clone(data),
	}, nil
}

func (e *Event) ReplayToBytes() []byte {
	return e.data
}
