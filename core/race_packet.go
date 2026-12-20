package core

import (
	"fmt"

	"mkw-server/core/records"
	"mkw-server/logging"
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

// TODO: Move away from a one byte magic.
const RacePacketMagic byte = 0xb

func isRacePacket(data []byte) bool {
	return len(data) >= records.HeaderLen && data[0] == RacePacketMagic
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

func parseRacePacket(data []byte, a *Aid) (*RacePacket, error) {
	// All Race packets must have a Header record, which is always 0x10 bytes.
	if len(data) < records.HeaderLen {
		return nil, fmt.Errorf("Invalid size, must be > 0x10. Actual is %d", len(data))
	}

	header, err := records.ParseHeader(data, a.aid)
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

	localPlayerCount := a.localPlayerCount()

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

func (r *RacePacket) containsSelect() bool {
	return r.Header.RoomSelectLen() == records.SelectLen
}

func (r *RacePacket) containsUser() bool {
	return r.Header.UserLen() != 0
}

func (r *RacePacket) handleRacePacket(a *Aid) error {
	// Set the isRacer flag. All players go through the voting screen before entering
	// a race. So we check for select records, which are only present during voting, to determine
	// if they are in the next race.
	if !a.isRacer && r.containsSelect() {
		logging.Log("Aid %d sent select!", a.aid)
		a.isRacer = true
	}

	raceInfo := r.RaceInfo
	if raceInfo == nil {
		return nil
	}

	// We only want to try to save client records if they've started the countdown.
	// We also want to ignore race packets containing a User record. User records are only
	// useful for players not currently in the race (ex, someone joining a public room), serves
	// no purpose for verification. We also want to stop recording packets once all players
	// finished the race (all player's RaceManager::RaceState == RaceState::Finished).
	if raceInfo.StartedRace() && !r.containsUser() && !room.everyoneFinishedRace {
		inGameTime := uint16(raceInfo.Time())
		if inGameTime < maxRaceFrames {
			a.sentRacePackets[inGameTime] = r
			// Need to check just in case packets were received out of order.
			if inGameTime > a.lastSentTime {
				a.lastSentTime = inGameTime
			}
		}
	}

	return nil
}

// Builds a race packet to be stored in replay file. Any fields that aren't needed to sync
// replays are to be removed.
func (r *RacePacket) createReplayRacePacket(raceModeLen int) ([]byte, error) {
	var b []byte

	h := r.Header
	b = append(b, h.ReplayToBytes()...)

	rInfo := r.RaceInfo
	if rInfo != nil {
		b = append(b, rInfo.ReplayToBytes()...)
	}

	rMode := r.RaceMode
	if rMode != nil {
		// Pass in the length of the race mode record set by the replay file.
		rModeBuf, err := rMode.ReplayToBytes(raceModeLen)
		if err != nil {
			return nil, err
		}
		b = append(b, rModeBuf...)
	}

	for _, rData := range r.RaceData {
		b = append(b, rData.ReplayToBytes()...)
	}

	for _, item := range r.Item {
		b = append(b, item.ReplayToBytes()...)
	}

	event := r.Event
	if event != nil {
		b = append(b, event.ReplayToBytes()...)
	}

	return b, nil
}
