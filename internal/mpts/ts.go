// Package mpts implements multi-program MPEG-TS demultiplexing.
package mpts

const (
	// PacketSize is the size of a MPEG-TS packet.
	PacketSize = 188

	syncByte = 0x47
	pidPAT   = 0x0000
	pidNull  = 0x1FFF
)

type packetHeader struct {
	tei        bool
	pusi       bool
	pid        uint16
	scrambling uint8
	adaptation bool
	payload    bool
	cc         uint8
}

func parsePacketHeader(pkt []byte) (packetHeader, bool) {
	if len(pkt) != PacketSize || pkt[0] != syncByte {
		return packetHeader{}, false
	}

	return packetHeader{
		tei:        pkt[1]&0x80 != 0,
		pusi:       pkt[1]&0x40 != 0,
		pid:        uint16(pkt[1]&0x1F)<<8 | uint16(pkt[2]),
		scrambling: pkt[3] >> 6,
		adaptation: pkt[3]&0x20 != 0,
		payload:    pkt[3]&0x10 != 0,
		cc:         pkt[3] & 0x0F,
	}, true
}

func packetPayload(pkt []byte, h packetHeader) []byte {
	if !h.payload {
		return nil
	}

	offset := 4
	if h.adaptation {
		if offset >= len(pkt) {
			return nil
		}

		offset += 1 + int(pkt[offset])
		if offset > len(pkt) {
			return nil
		}
	}

	return pkt[offset:]
}

func packetizeSection(pid uint16, cc *uint8, section []byte) []byte {
	var out []byte
	first := true

	for len(section) > 0 {
		pkt := make([]byte, PacketSize)
		pkt[0] = syncByte
		pkt[1] = byte(pid>>8) & 0x1F
		if first {
			pkt[1] |= 0x40
		}
		pkt[2] = byte(pid)
		pkt[3] = 0x10 | (*cc & 0x0F)
		*cc = (*cc + 1) & 0x0F

		offset := 4
		if first {
			pkt[offset] = 0
			offset++
			first = false
		}

		n := copy(pkt[offset:], section)
		section = section[n:]
		for i := offset + n; i < PacketSize; i++ {
			pkt[i] = 0xFF
		}

		out = append(out, pkt...)
	}

	return out
}
