package core

import (
	"fmt"

	"mkw-server/core/records"
)

const NoIdx = 0xff

func setRaceConfig() error {
	raceConfig = RaceConfig{}
	isRaceConfigSet = false

	var firstAid bool = true
	var unanimousRaceConfig RaceConfig
	for _, a := range aids {
		if a == nil || !a.isRacer {
			continue
		}

		aidsRaceConfig := a.raceConfig

		if firstAid {
			firstAid = false
			unanimousRaceConfig = aidsRaceConfig
			continue
		}

		if !unanimousRaceConfig.equals(aidsRaceConfig) {
			return fmt.Errorf("aid %d's raceConfig goes against the unanimous config", a.aid)
		}
	}

	// Everyone agrees on the config, set it for the replay.
	raceConfig = unanimousRaceConfig
	isRaceConfigSet = true

	return nil
}

func (r *RaceConfig) equals(r2 RaceConfig) bool {
	return r.Course == r2.Course && r.EngineClass == r2.EngineClass && r.GameMode == r2.GameMode && r.BattleType == r2.BattleType && r.GameModeFlags == r2.GameModeFlags
}

// Returns the lastSentTime if disconnected, raceFinishTime if not
func (a *Aid) getEndTime(disconnected bool) uint16 {
	if disconnected {
		return a.lastSentTime
	}
	return a.raceFinishTime
}

func (a *Aid) createAidRecord(disconnected bool) (*AidRecord, error) {
	endTime := a.getEndTime(disconnected)
	idxToAid := a.idxToAidMap()

	return &AidRecord{
		Aid:              a.aid,
		IntroWaitTime:    a.introWaitTime,
		RaceFinishTime:   endTime,
		Disconnected:     disconnected,
		LocalPlayerCount: byte(a.localPlayerCount()),
		AidConfig:        a.aidConfig,
		IdxToAidMap:      idxToAid,
		TimeRecvPackets:  a.createTimeRecvPackets(idxToAid, endTime),
	}, nil
}

// Create a mapping of slice indexes to aid for quicker lookup
// of the time we received a race packet from a particular aid.
func (a *Aid) idxToAidMap() []byte {
	var out []byte
	for _, aid := range aidsAtRaceStart {
		if aid != a.aid {
			out = append(out, aid)
		}
	}
	return out
}

// Create a mapping of aid to slice index, also for quicker lookup.
func (a *Aid) aidToIdxMap(idxToAid []byte) [12]byte {
	var aidToIdx [12]byte
	for i := range aidToIdx {
		aidToIdx[i] = NoIdx
	}
	for idx, aid := range idxToAid {
		aidToIdx[aid] = byte(idx)
	}
	return aidToIdx
}

func (a *Aid) createTimeRecvPackets(idxToAid []byte, endTime uint16) [][]uint16 {
	aidToIdx := a.aidToIdxMap(idxToAid)

	numFrames := endTime

	timeRecvPackets := make([][]uint16, len(idxToAid))
	for i := range timeRecvPackets {
		timeRecvPackets[i] = make([]uint16, numFrames)
	}

	// Loop over all RaceFrame to get the SentTime of the sending aid.
	var t uint16
	for t = 0; t < numFrames; t++ {
		frame := &a.raceFrames[t]
		for senderAid, sentTime := range frame.SentTime {
			idx := aidToIdx[senderAid]
			if idx == NoIdx {
				continue
			}
			timeRecvPackets[idx][t] = sentTime
		}
	}

	return timeRecvPackets
}

func saveDisconnectedAidRecord(a *Aid) error {
	r, err := a.createAidRecord(true)
	if err != nil {
		return err
	}

	r.Disconnected = true
	disconnectedAidRecords = append(disconnectedAidRecords, *r)

	err = a.saveDisconnectedRacePacketRecord()
	if err != nil {
		return err
	}

	for _, p := range a.players {
		saveDisconnectedPlayerRecord(p, a.lastSentTime)
	}

	return nil
}

func (p *Player) createPlayerRecord(lastSentTime uint16) PlayerRecord {
	playerRecord := PlayerRecord{
		Config:    p.config,
		RaceFrame: p.frames[:lastSentTime],
	}

	return playerRecord
}

func saveDisconnectedPlayerRecord(p *Player, lastSentTime uint16) {
	record := p.createPlayerRecord(lastSentTime)
	disconnectedPlayersRecords = append(disconnectedPlayersRecords, record)
}

const NoPacket = 0xffff

func (a *Aid) createRacePacketRecord() (*RacePacketRecord, error) {
	// Trim off everything after the last sent packet.
	sentPackets := a.sentRacePackets[:a.lastSentTime+1]

	var totalSize uint32
	timeToOffset := make([]uint16, len(sentPackets))
	var packetOffsets []uint32
	var packets [][]byte

	localPlayerCount := a.localPlayerCount()
	raceModeLen := records.CalcRaceModeLen(raceConfig.GameMode, localPlayerCount)

	for t, p := range sentPackets {
		if p == nil {
			// Mark no packet at this time.
			timeToOffset[t] = NoPacket
			continue
		}

		// Take out what we don't need for replays and calculate offsets.
		replayPacket, err := p.createReplayRacePacket(raceModeLen)
		if err != nil {
			return nil, fmt.Errorf("createRacePacketRecord() aid %d error: %w", a.aid, err)
		}
		timeToOffset[t] = uint16(len(packets))
		packetOffsets = append(packetOffsets, totalSize)
		packets = append(packets, replayPacket)
		totalSize += uint32(len(replayPacket))
	}

	rec := RacePacketRecord{
		Aid: a.aid,
		Index: RacePacketIndex{
			Info: RacePacketInfo{
				TotalSize:          totalSize,
				TimeToOffsetIdxLen: uint16(len(sentPackets)),
				RacePacketCount:    uint16(len(packets)),
			},
			TimeToOffsetIdx: timeToOffset,
			PacketOffsets:   packetOffsets,
		},
		RacePackets: packets,
	}

	return &rec, nil
}

func (a *Aid) saveDisconnectedRacePacketRecord() error {
	rec, err := a.createRacePacketRecord()
	if err != nil {
		return err
	}

	disconnectedRacePacketRecords = append(disconnectedRacePacketRecords, *rec)
	return nil
}
