package mpts

import "bytes"

// DemuxerCallbacks contains the demuxer callbacks.
type DemuxerCallbacks struct {
	OnProgramAdded   func(*Program)
	OnProgramUpdated func(*Program)
	OnProgramRemoved func(*Program)
}

// Demuxer separates the programs of a multi-program MPEG-TS.
type Demuxer struct {
	callbacks         DemuxerCallbacks
	programs          map[uint16]*Program
	pmtPIDs           map[uint16]*Program
	pidOwner          map[uint16]*Program
	assemblers        map[uint16]*sectionAssembler
	transportStreamID uint16
}

// NewDemuxer allocates a Demuxer.
func NewDemuxer(callbacks DemuxerCallbacks) *Demuxer {
	return &Demuxer{
		callbacks:  callbacks,
		programs:   make(map[uint16]*Program),
		pmtPIDs:    make(map[uint16]*Program),
		pidOwner:   make(map[uint16]*Program),
		assemblers: make(map[uint16]*sectionAssembler),
	}
}

// TransportStreamID returns the transport stream ID found in the PAT.
func (d *Demuxer) TransportStreamID() uint16 {
	return d.transportStreamID
}

// Programs returns the currently known programs.
func (d *Demuxer) Programs() []*Program {
	out := make([]*Program, 0, len(d.programs))
	for _, p := range d.programs {
		out = append(out, p)
	}

	return out
}

// ProcessPacket processes a MPEG-TS packet.
func (d *Demuxer) ProcessPacket(pkt []byte) {
	h, ok := parsePacketHeader(pkt)
	if !ok || h.tei || h.pid == pidNull {
		return
	}

	if h.pid == pidPAT || d.pmtPIDs[h.pid] != nil {
		payload := packetPayload(pkt, h)
		if payload == nil {
			return
		}

		a := d.assemblers[h.pid]
		if a == nil {
			a = &sectionAssembler{}
			d.assemblers[h.pid] = a
		}

		a.push(payload, h.pusi, func(section []byte) {
			d.handleSection(h.pid, section)
		})
		return
	}

	p := d.pidOwner[h.pid]
	if p == nil || p.sink == nil || p.Encrypted || h.scrambling != 0 {
		return
	}

	p.sink.WritePacket(pkt)
}

func (d *Demuxer) handleSection(pid uint16, section []byte) {
	if pid == pidPAT {
		pat, err := parsePAT(section)
		if err != nil {
			return
		}

		d.handlePAT(pat)
		return
	}

	pmt, err := parsePMT(section)
	if err != nil {
		return
	}

	d.handlePMT(pid, pmt)
}

func (d *Demuxer) handlePAT(pat *patData) {
	if pat.TransportStreamID != 0 {
		d.transportStreamID = pat.TransportStreamID
	}

	desired := make(map[uint16]uint16, len(pat.Programs))
	for _, program := range pat.Programs {
		desired[program.Number] = program.PMTPID
	}

	for _, p := range d.programs {
		pmtPID, ok := desired[p.Number]
		if !ok {
			d.removeProgram(p)
			continue
		}

		if p.PMTPID != pmtPID {
			delete(d.pmtPIDs, p.PMTPID)
			delete(d.assemblers, p.PMTPID)
			p.PMTPID = pmtPID
			d.pmtPIDs[pmtPID] = p
			d.assemblers[pmtPID] = &sectionAssembler{}
		}
	}

	for number, pmtPID := range desired {
		if _, ok := d.programs[number]; ok {
			continue
		}

		p := &Program{
			Number: number,
			PMTPID: pmtPID,
		}
		d.programs[number] = p
		d.pmtPIDs[pmtPID] = p
		d.assemblers[pmtPID] = &sectionAssembler{}

		if d.callbacks.OnProgramAdded != nil {
			d.callbacks.OnProgramAdded(p)
		}
	}
}

func (d *Demuxer) removeProgram(p *Program) {
	for pid := range p.pids {
		if d.pidOwner[pid] == p {
			delete(d.pidOwner, pid)
		}
	}

	delete(d.pmtPIDs, p.PMTPID)
	delete(d.assemblers, p.PMTPID)
	delete(d.programs, p.Number)

	if d.callbacks.OnProgramRemoved != nil {
		d.callbacks.OnProgramRemoved(p)
	}
}

func (d *Demuxer) handlePMT(pid uint16, pmt *pmtData) {
	p := d.pmtPIDs[pid]
	if p == nil || p.Number != pmt.ProgramNumber {
		return
	}

	if p.Version == pmt.Version && bytes.Equal(p.PMTSection, pmt.Section) {
		return
	}

	for streamPID := range p.pids {
		if d.pidOwner[streamPID] == p {
			delete(d.pidOwner, streamPID)
		}
	}

	p.Version = pmt.Version
	p.PCRPID = pmt.PCRPID
	p.Streams = pmt.Streams
	p.Encrypted = pmt.Encrypted
	p.PMTSection = pmt.Section
	p.rebuildPIDs()

	for streamPID := range p.pids {
		if owner := d.pidOwner[streamPID]; owner == nil || owner == p {
			d.pidOwner[streamPID] = p
		}
	}

	if d.callbacks.OnProgramUpdated != nil {
		d.callbacks.OnProgramUpdated(p)
	}
}
