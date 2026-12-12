package records

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
)

const HeaderLen = 0x10

// TODO: Revert added/modified fields back to vanilla 4 byte magic when race packet record
// expansion is implemented.
type Header struct {
	// Modified: Magic field was 4 bytes in vanilla and mkw-server makes it 1 byte.
	magic byte
	// Added: Aid of the sender.
	myAid byte
	// Added: Bitfield of aids that will receive this race packet (recipients & (1 << aid) != 0).
	recipients    uint16
	crc32         uint32
	headerLen     byte
	raceInfoLen   byte
	raceModeLen   byte
	roomSelectLen byte
	raceDataLen   byte
	userLen       byte
	itemLen       byte
	eventLen      byte
}

func ParseHeader(data []byte, aid byte) (*Header, error) {
	magic := data[0]

	myAid := data[1]
	if myAid != aid {
		return nil, fmt.Errorf("myAid != aid (%d, %d)", myAid, aid)
	}

	recipients := binary.BigEndian.Uint16(data[2:4])

	crc := binary.BigEndian.Uint32(data[4:8])
	if crc == 0 {
		return nil, errors.New("checksum is 0")
	}

	// crc calculation doesn't include the crc itself. Clear it now, restore after check.
	clear(data[4:8])

	calcCRC := crc32.ChecksumIEEE(data)
	if crc != calcCRC {
		return nil, fmt.Errorf("crc != calcCRC (%d != %d)", crc, calcCRC)
	}

	binary.BigEndian.PutUint32(data[4:8], calcCRC)

	headerLen := data[8]
	if headerLen != HeaderLen {
		return nil, fmt.Errorf("headerLen (%d) != %d", headerLen, HeaderLen)
	}

	// Header is the only record that *must* exist. All other records may or may not exist.
	raceInfoLen := data[9]
	if raceInfoLen != 0 && raceInfoLen != RaceInfoLen {
		return nil, fmt.Errorf("raceInfoLen (%d) != (0, %d)", raceInfoLen, RaceInfoLen)
	}

	raceModeLen := data[10]
	if raceModeLen != 0 && raceModeLen != RaceModeLen {
		return nil, fmt.Errorf("raceModeLen (%d) != (0, %d)", raceModeLen, RaceModeLen)
	}

	roomSelectLen := data[11]
	// Room and Select record lengths are both stored at this offset. Only one is present at once.
	if roomSelectLen != 0 && roomSelectLen != RoomLen && roomSelectLen != SelectLen {
		return nil, fmt.Errorf("roomSelectLen (%d) != (0, %d, %d)", roomSelectLen, RoomLen, SelectLen)
	}

	raceDataLen := data[12]
	// Either not present or one per local player.
	if raceDataLen != 0 && raceDataLen != RaceDataLen && raceDataLen != (RaceDataLen*2) {
		return nil, fmt.Errorf("raceDataLen (%d) != (0, %d)", raceDataLen, RaceDataLen)
	}

	userLen := data[13]
	if userLen != 0 && userLen != UserLen {
		return nil, fmt.Errorf("userLen (%d) != (0, %d)", userLen, UserLen)
	}

	itemLen := data[14]
	// Either not present or one per local player.
	if itemLen != 0 && itemLen != ItemLen && itemLen != (ItemLen*2) {
		return nil, fmt.Errorf("itemLen (%d) != (0, %d)", itemLen, ItemLen)
	}

	eventLen := data[15]
	// Event can vary in record length.
	if eventLen != 0 && !(eventLen >= EventMinLen && eventLen <= EventMaxLen) {
		return nil, fmt.Errorf("eventLen (%d) != 0 && %d <= eventLen <= %d", eventLen, EventMinLen, EventMaxLen)
	}

	header := &Header{
		magic:         magic,
		myAid:         myAid,
		recipients:    recipients,
		crc32:         calcCRC,
		headerLen:     headerLen,
		raceInfoLen:   raceInfoLen,
		raceModeLen:   raceModeLen,
		roomSelectLen: roomSelectLen,
		raceDataLen:   raceDataLen,
		userLen:       userLen,
		itemLen:       itemLen,
		eventLen:      eventLen,
	}

	if header.length() != len(data) {
		return nil, fmt.Errorf("header.length() != len(data) (%d != %d)", header.length(), len(data))
	}

	return header, nil
}

func (h *Header) ReplayToBytes() []byte {
	var b []byte
	b = append(b, h.magic)
	b = append(b, h.myAid)
	b = binary.BigEndian.AppendUint16(b, h.recipients)
	// Set to 0 since the CRC will be recalculated.
	b = binary.BigEndian.AppendUint32(b, 0)
	b = append(b, h.headerLen)
	b = append(b, h.raceInfoLen)
	b = append(b, h.raceModeLen)
	// Replays don't use User or Room/Select record so zero the lengths for those records.
	b = append(b, 0)
	b = append(b, h.raceDataLen)
	b = append(b, 0)
	b = append(b, h.itemLen)
	b = append(b, h.eventLen)

	return b
}

func (h *Header) MyAid() byte {
	return h.myAid
}

func (h *Header) length() int {
	return int(h.headerLen) + int(h.raceInfoLen) + int(h.raceModeLen) + int(h.roomSelectLen) + int(h.raceDataLen) + int(h.userLen) + int(h.itemLen) + int(h.eventLen)
}

func (h *Header) RaceInfoLen() byte {
	return h.raceInfoLen
}

func (h *Header) RaceModeLen() byte {
	return h.raceModeLen
}

func (h *Header) RoomSelectLen() byte {
	return h.roomSelectLen
}

func (h *Header) RaceDataLen() byte {
	return h.raceDataLen
}

func (h *Header) UserLen() byte {
	return h.userLen
}

func (h *Header) ItemLen() byte {
	return h.itemLen
}

func (h *Header) EventLen() byte {
	return h.eventLen
}
