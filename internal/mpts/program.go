package mpts

// PacketSink receives MPEG-TS packets belonging to a program.
type PacketSink interface {
	WritePacket(pkt []byte)
}

// Stream is an elementary stream of a program.
type Stream struct {
	PID  uint16
	Type uint8
}

// Program is a MPEG-TS program.
type Program struct {
	Number     uint16
	PMTPID     uint16
	PCRPID     uint16
	Version    uint8
	Streams    []Stream
	Encrypted  bool
	PMTSection []byte

	sink PacketSink
	pids map[uint16]struct{}
}

// SetSink sets the packet sink of the program.
func (p *Program) SetSink(s PacketSink) {
	p.sink = s
}

func (p *Program) rebuildPIDs() {
	p.pids = make(map[uint16]struct{}, 1+len(p.Streams))

	if p.PCRPID != 0 && p.PCRPID != pidNull {
		p.pids[p.PCRPID] = struct{}{}
	}

	for _, s := range p.Streams {
		p.pids[s.PID] = struct{}{}
	}
}
