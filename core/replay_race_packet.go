package core

const (
	RaceModeSize 	= 0x28
	RaceDataSize 	= 0x40
	ItemSize	 	= 0x8
	MaxEventSize 	= 0xf8
)

type Header struct {
	size uint16
}

type RaceInfo struct {
	time uint16
}

type RaceMode struct {
	data [RaceModeSize]byte
}

type RaceData struct {
	data [RaceDataSize]byte
}

type Item struct {
	data [ItemSize]byte
}

type Event struct {
	// The replay file will only save the size specified in the header, which is rarely close to the max size.
	data [MaxEventSize]byte
}

type ReplayRacePacket struct {

}
