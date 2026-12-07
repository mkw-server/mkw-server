package core

import (
	"fmt"

	"mkw-server/core/records"
)

type RacePacket struct {
	Header   *records.Header
	RaceInfo *records.RaceInfo
	RaceMode *records.RaceMode
	Room     *records.Room
	Select   *records.Select
	RaceData []*records.RaceData // one per player (not aid)
	User     *records.User
	Item     []*records.Item // one per player (not aid)
	Event    *records.Event
}

type reader struct {
	data   []byte
	offset int
}

// Returns the next n bytes or nil if the record doesn't exist.
func (r *reader) next(n byte) []byte {
	if n == 0 {
		return nil
	}

	record := r.data[r.offset : r.offset+int(n)]
	r.offset += int(n)
	return record
}

// Splits record into per-player records.
func splitRecord(record []byte, recordLen int, localPlayerCount int) ([][]byte, error) {
	if len(record) != recordLen*localPlayerCount {
		return nil, fmt.Errorf("size %d != %d * %d local players", len(record), recordLen, localPlayerCount)
	}

	out := make([][]byte, localPlayerCount)
	for i := 0; i < localPlayerCount; i++ {
		out[i] = record[i*recordLen : (i+1)*recordLen]
	}
	return out, nil
}

func parseRacePacket(data []byte, localPlayerCount int) (*RacePacket, error) {
	// All Race packets must have a Header record, which is always 0x10 bytes.
	if len(data) < records.HeaderLen {
		return nil, fmt.Errorf("Invalid size, must be > 0x10. Actual is %d", len(data))
	}

	header, err := records.ParseHeader(data)
	if err != nil {
		return nil, fmt.Errorf("Header parsing failure: %w", err)
	}

	p := &RacePacket{
		Header: header,
	}
	r := reader{data: data, offset: records.HeaderLen}

	raceInfo := r.next(header.RaceInfoLen())
	if raceInfo != nil {
		p.RaceInfo, err = records.ParseRaceInfo(raceInfo)
		if err != nil {
			return nil, fmt.Errorf("RaceInfo parsing failure: %w", err)
		}
	}

	raceMode := r.next(header.RaceModeLen())
	if raceMode != nil {
		p.RaceMode, err = records.ParseRaceMode(raceMode)
		if err != nil {
			return nil, fmt.Errorf("RaceMode parsing failure: %w", err)
		}
	}

	// Room and Select record lengths are both stored at this offset. Only one is present at once.
	roomSelect := r.next(header.RoomSelectLen())
	if len(roomSelect) == records.RoomLen {
		p.Room, err = records.ParseRoom(roomSelect)
		if err != nil {
			return nil, fmt.Errorf("Room parsing failure: %w", err)
		}
	} else if len(roomSelect) == records.SelectLen {
		p.Select, err = records.ParseSelect(roomSelect, isAidInRoom)
		if err != nil {
			return nil, fmt.Errorf("Select parsing failure: %w", err)
		}
	}

	raceData := r.next(header.RaceDataLen())
	if raceData != nil {
		raceDatas, err := splitRecord(raceData, records.RaceDataLen, localPlayerCount)
		if err != nil {
			return nil, fmt.Errorf("RaceData parsing failure: %w", err)
		}
		for _, d := range raceDatas {
			rd, err := records.ParseRaceData(d)
			if err != nil {
				return nil, fmt.Errorf("RaceData parsing failure: %w", err)
			}
			p.RaceData = append(p.RaceData, rd)
		}
	}

	user := r.next(header.UserLen())
	if user != nil {
		p.User, err = records.ParseUser(user)
		if err != nil {
			return nil, fmt.Errorf("User parsing failure: %w", err)
		}
	}

	item := r.next(header.ItemLen())
	if item != nil {
		items, err := splitRecord(item, records.ItemLen, localPlayerCount)
		if err != nil {
			return nil, fmt.Errorf("Item parsing failure: %w", err)
		}
		for _, d := range items {
			it, err := records.ParseItem(d)
			if err != nil {
				return nil, fmt.Errorf("Item parsing failure: %w", err)
			}
			p.Item = append(p.Item, it)
		}
	}

	event := r.next(header.EventLen())
	if event != nil {
		p.Event, err = records.ParseEvent(event)
		if err != nil {
			return nil, fmt.Errorf("Event parsing failure: %w", err)
		}
	}

	return p, nil
}
