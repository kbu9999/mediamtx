package mpts

import "io"

// Remuxer converts a single program into a standalone MPEG-TS.
type Remuxer struct {
	w                 io.Writer
	transportStreamID uint16
	patVersion        uint8
	patCC             uint8
	pmtCC             uint8
	patSection        []byte
	pmtSection        []byte
	pmtPID            uint16
}

// NewRemuxer allocates a Remuxer.
func NewRemuxer(w io.Writer, transportStreamID uint16) *Remuxer {
	if transportStreamID == 0 {
		transportStreamID = 1
	}

	return &Remuxer{
		w:                 w,
		transportStreamID: transportStreamID,
	}
}

// Update rebuilds the PAT and PMT of a program.
func (r *Remuxer) Update(p *Program) error {
	r.patVersion = (r.patVersion + 1) & 0x1F
	r.patSection = buildPAT(r.transportStreamID, r.patVersion, p.Number, p.PMTPID)
	r.pmtSection = p.PMTSection
	r.pmtPID = p.PMTPID

	return r.SendPSI()
}

// SendPSI writes the PAT and PMT to the output.
func (r *Remuxer) SendPSI() error {
	var out []byte

	if r.patSection != nil {
		out = append(out, packetizeSection(pidPAT, &r.patCC, r.patSection)...)
	}

	if r.pmtSection != nil {
		out = append(out, packetizeSection(r.pmtPID, &r.pmtCC, r.pmtSection)...)
	}

	if len(out) == 0 {
		return nil
	}

	_, err := r.w.Write(out)
	return err
}

// WritePacket writes a MPEG-TS packet to the output.
func (r *Remuxer) WritePacket(pkt []byte) {
	_, _ = r.w.Write(pkt)
}
