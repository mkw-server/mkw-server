package core

import (
	"encoding/binary"
	"fmt"
	"net"
	"slices"
	"time"

	"mkw-server/logging"
	"mkw-server/util"
)

// WFCTalkerInterface allows Room/Aid to interact with WFC without circular dependency
type WFCTalkerInterface interface {
	SendPacketDataToWFC(data []byte) error
}

type Room struct {

	// UDP connection for the room, all aids send/receive from this (hopefully this won't a large bottleneck with 12 aids)
	conn      net.PacketConn
	addr      *net.UDPAddr
	broadcast chan []byte // channel for broadcasting packets to all aids

	aidBitmap uint32

	// Indicates if the countdown can start. Set when all aids are ready and reset when
	// all aids started the countdown.
	countdownState bool

	// Flag for if everyone in the room has finished the current race.
	everyoneFinishedRace bool
}

var room *Room

func InitRoom(roomAddr *net.UDPAddr) error {
	room = &Room{
		addr: roomAddr,
		// 256 came out of nowhere, needs to be tested
		broadcast: make(chan []byte, 256),
	}

	logging.Log("Room created successfully!", roomAddr.String())
	return nil
}

// Starts the listener and broadcaster goroutines
func StartRoom() {
	if room.addr == nil {
		logging.Log("Room address is nil, cannot start room")
		return
	}

	if room.conn != nil {
		logging.Log("Room is already started")
		return
	}

	conn, err := net.ListenPacket("udp", room.addr.String())
	if err != nil {
		logging.Log("Failed to start room at address %s: %v", room.addr.String(), err)
		return
	}
	logging.Log("Room listening on %s", room.addr.String())

	room.conn = conn

	go readLoop()
	go broadcastLoop()
	go pingLoop()
}

func readLoop() {
	buf := make([]byte, 512)
	for {
		n, addr, err := room.conn.ReadFrom(buf)
		if err != nil {
			logging.Log("Error reading from connection: %v", err)
			return
		}

		a := aids[addr.String()]
		if a == nil {
			logging.Log("Non-aid sent a packet. Address: %v", addr)
			continue
		}

		handlePacket(a, append([]byte{}, buf[:n]...))
	}
}

func handlePacket(a *Aid, data []byte) {
	if !a.readyForCountdown && isReadyPacket(data) {
		handleAidReady(a)
		return
	}

	if a.readyForCountdown && hasCountdownStarted(data) {
		handleAidStartedCountdown(a)
		return
	}

	if isPongPacket(data) {
		handlePongPacket(a)
		return
	}

	if len(data) == a.raceFrameSize && isRaceFramePacket(binary.BigEndian.Uint16(data)) {
		err := handleRaceFrame(a, data)
		if err != nil {
			logging.Log("aid %d handleRaceFrame err %v", a.aid, err)
		}
		return
	}

	if isTimePacket(data, introWaitTimeMagic) {
		err := handleIntroWaitTimePacket(a, data)
		if err != nil {
			logging.Log("aid %d intro wait time handling error: %v", a.aid, err)
		}
		return
	}

	if isTimePacket(data, finishTimeMagic) {
		err := handleFinishTimePacket(a, data)
		if err != nil {
			logging.Log("aid %d finish time handling error: %v", a.aid, err)
		}
		return
	}

	if a.calcConfigSize() == len(data) && isConfigPacket(data) {
		err := handleConfigPacket(a, data)
		if err != nil {
			logging.Log("aid %d handleConfigPacket err: %v", a.aid, err)
		}
		return
	}

	if isRacePacket(data) {
		// Parse and validate the race packet.
		// TODO: This might not scale well with player count.
		r, err := parseRacePacket(data, a)
		if err != nil {
			logging.Log("parseRacePacket() aid %d, err: %v", a.aid, err)
			return
		}

		// Do various packet handling based off the contents of the race packet.
		err = r.handleRacePacket(a)
		if err != nil {
			logging.Log("aid %d handleRacePacket() failed: %v", a.aid, err)
			return
		}

		room.broadcast <- data
		return
	}
}

func broadcastLoop() {
	for pkt := range room.broadcast {
		// Offset 0x1 contains the sender's aid (validated upon being parsed).
		// Offsets 0x2-0x3 are the recipient aids. See header.go for more info.
		sendersAid := pkt[1]
		aidBitmap := binary.BigEndian.Uint16(pkt[2:4])
		recipients := util.GetSendToAids(aidBitmap)

		for _, aid := range *recipients {
			a := getAid(aid)
			if a == nil {
				// This can happen when someone left, but wfc-server hasn't yet informed other aids yet
				continue
			}

			if aid == sendersAid {
				logging.Log("Attempted to send from %d to %d", sendersAid, aid)
				continue
			}

			_, err := room.conn.WriteTo(pkt, a.addr)
			if err != nil {
				logging.Log("Error writitng to aid %d", a.aid)
				continue
			}
		}
	}
}

// Sends a ping to all aids every 1/2 seconds.
func pingLoop() {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for range ticker.C {
		for _, a := range aids {
			if a == nil {
				continue
			}
			sendPing(a)
		}
	}
}

func getAid(aid byte) *Aid {
	for addr, a := range aids {
		if addr == "" || a == nil {
			continue
		}

		if a.aid == aid {
			return a
		}
	}
	return nil
}

func AddAidToRoom(aidAddr string, aid byte, hasGuest bool) error {
	if _, exists := aids[aidAddr]; exists {
		return fmt.Errorf("Aid %s already exists in room", aidAddr)
	}

	room.aidBitmap = util.SetAid(room.aidBitmap, aid)
	a, err := NewAid(aidAddr, room, aid, hasGuest)
	if err != nil {
		return fmt.Errorf("Failed to create aid %s due to", aidAddr)
	}

	aids[aidAddr] = a

	logging.Log("Successfully added aid %s (aid: %d). Aid count is %d", aidAddr, a.aid, GetCurrentAidCount())
	return nil
}

func RemoveAidFromRoom(aidAddr string) error {
	a, _ := aids[aidAddr]

	if a == nil {
		return fmt.Errorf("Aid %s not in room, can't remove", aidAddr)
	}

	// If someone is in the race and is removed, create whatever is needed from them to create
	// a replay file before they're deleted from memory.
	if !replayFileCreated && slices.Contains(aidsAtRaceStart, a.aid) {
		err := saveDisconnectedAidRecord(a)
		if err != nil {
			// Just log, don't return since we need to delete aid no matter what.
			logging.Log("RemoveAidFromRoom() failed aid %d: %v", a.aid, err)
		}
	}

	room.aidBitmap = util.ClearAid(room.aidBitmap, a.aid)

	logging.Log("Successfully removed aid %s (aid: %d). Aid count is %d", aidAddr, a.aid, GetCurrentAidCount())

	delete(aids, aidAddr)
	return nil
}

// gets the aid if the aid is the room's host
func GetHost(aidAddr string) *Aid {
	a, _ := aids[aidAddr]

	if a == nil {
		logging.Log("Aid %s not in room, can't remove")
		return nil
	}

	return nil
}

func GetRoomAddr() string {
	return room.addr.String()
}

func GetCurrentAidCount() int {
	return len(aids)
}

func CloseRoom() {
	room.conn.Close()
}

func RoomInitialized() bool {
	return room != nil
}

func isAidInRoom(aid byte) bool {
	for _, a := range aids {
		if a == nil {
			continue
		}

		if a.aid == aid {
			return true
		}
	}
	return false
}

func playerCount() byte {
	var count byte
	for _, a := range aids {
		if a == nil || !a.isRacer {
			continue
		}
		count += byte(len(a.players))
	}
	return count
}
