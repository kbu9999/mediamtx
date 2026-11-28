package mpts

import (
	"encoding/binary"
)

func buildPATMulti(transportStreamID uint16, version uint8, programs []patProgram) []byte {
	sectionLength := 5 + 4*len(programs) + 4
	section := make([]byte, 3+sectionLength)
	section[0] = 0x00
	section[1] = 0xB0 | byte(sectionLength>>8)&0x0F
	section[2] = byte(sectionLength)
	binary.BigEndian.PutUint16(section[3:], transportStreamID)
	section[5] = 0xC1 | (version&0x1F)<<1
	section[6] = 0
	section[7] = 0

	offset := 8
	for _, program := range programs {
		binary.BigEndian.PutUint16(section[offset:], program.Number)
		section[offset+2] = 0xE0 | byte(program.PMTPID>>8)&0x1F
		section[offset+3] = byte(program.PMTPID)
		offset += 4
	}

	binary.BigEndian.PutUint32(section[len(section)-4:], crc32MPEG(section[:len(section)-4]))

	return section
}

func makePacket(pid uint16, cc uint8, payload []byte, pusi bool) []byte {
	pkt := make([]byte, PacketSize)
	pkt[0] = syncByte
	pkt[1] = byte(pid>>8) & 0x1F
	if pusi {
		pkt[1] |= 0x40
	}
	pkt[2] = byte(pid)
	pkt[3] = 0x10 | (cc & 0x0F)
	copy(pkt[4:], payload)
	for i := 4 + len(payload); i < PacketSize; i++ {
		pkt[i] = 0xFF
	}

	return pkt
}

func feed(d *Demuxer, data []byte) {
	for len(data) >= PacketSize {
		d.ProcessPacket(data[:PacketSize])
		data = data[PacketSize:]
	}
}

type testSink struct {
	packets [][]byte
}

func (s *testSink) WritePacket(pkt []byte) {
	s.packets = append(s.packets, append([]byte(nil), pkt...))
}
