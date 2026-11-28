package mpts

import (
	"encoding/binary"
)

func buildPMT(program uint16, version uint8, pcrPID uint16, streams []Stream, encrypted bool) []byte {
	var programInfo []byte
	if encrypted {
		programInfo = []byte{0x09, 0x04, 0x00, 0x01, 0xE0, 0x00}
	}

	sectionLength := 9 + len(programInfo) + 5*len(streams) + 4
	section := make([]byte, 3+sectionLength)
	section[0] = 0x02
	section[1] = 0xB0 | byte(sectionLength>>8)&0x0F
	section[2] = byte(sectionLength)
	binary.BigEndian.PutUint16(section[3:], program)
	section[5] = 0xC1 | (version&0x1F)<<1
	section[6] = 0
	section[7] = 0
	section[8] = 0xE0 | byte(pcrPID>>8)&0x1F
	section[9] = byte(pcrPID)
	section[10] = 0xF0 | byte(len(programInfo)>>8)&0x0F
	section[11] = byte(len(programInfo))

	offset := 12
	copy(section[offset:], programInfo)
	offset += len(programInfo)

	for _, stream := range streams {
		section[offset] = stream.Type
		section[offset+1] = 0xE0 | byte(stream.PID>>8)&0x1F
		section[offset+2] = byte(stream.PID)
		section[offset+3] = 0xF0
		section[offset+4] = 0
		offset += 5
	}

	binary.BigEndian.PutUint32(section[len(section)-4:], crc32MPEG(section[:len(section)-4]))

	return section
}
