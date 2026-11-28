package mpts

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
