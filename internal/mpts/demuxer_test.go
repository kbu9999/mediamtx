package mpts

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func newTestDemuxer(t *testing.T) (*Demuxer, map[uint16]*testSink, *[]uint16, *[]uint16, *[]uint16) {
	t.Helper()

	added := &[]uint16{}
	updated := &[]uint16{}
	removed := &[]uint16{}
	sinks := make(map[uint16]*testSink)

	d := NewDemuxer(DemuxerCallbacks{
		OnProgramAdded: func(p *Program) {
			*added = append(*added, p.Number)
			s := &testSink{}
			p.SetSink(s)
			sinks[p.Number] = s
		},
		OnProgramUpdated: func(p *Program) {
			*updated = append(*updated, p.Number)
		},
		OnProgramRemoved: func(p *Program) {
			*removed = append(*removed, p.Number)
		},
	})

	return d, sinks, added, updated, removed
}

func TestDemuxer(t *testing.T) {
	d, sinks, added, updated, removed := newTestDemuxer(t)

	pat := buildPATWithPrograms(1, 0, []patProgram{{Number: 1, PMTPID: 0x100}, {Number: 2, PMTPID: 0x200}})
	pmt1 := buildPMT(1, 0, 0x101, []Stream{{PID: 0x101, Type: 0x1B}, {PID: 0x102, Type: 0x0F}}, false)
	pmt2 := buildPMT(2, 0, 0x201, []Stream{{PID: 0x201, Type: 0x1B}, {PID: 0x202, Type: 0x0F}}, false)

	ccPAT := uint8(0)
	ccPMT1 := uint8(0)
	ccPMT2 := uint8(0)
	feed(d, packetizeSection(pidPAT, &ccPAT, pat))
	feed(d, packetizeSection(0x100, &ccPMT1, pmt1))
	feed(d, packetizeSection(0x200, &ccPMT2, pmt2))

	require.ElementsMatch(t, []uint16{1, 2}, *added)
	require.ElementsMatch(t, []uint16{1, 2}, *updated)

	feed(d, makePacket(0x101, 0, []byte{1}, true))
	feed(d, makePacket(0x102, 0, []byte{2}, true))
	feed(d, makePacket(0x201, 0, []byte{3}, true))
	feed(d, makePacket(0x202, 0, []byte{4}, true))

	require.Len(t, sinks[1].packets, 2)
	require.Len(t, sinks[2].packets, 2)

	feed(d, packetizeSection(pidPAT, &ccPAT, pat))
	feed(d, packetizeSection(0x100, &ccPMT1, pmt1))
	require.ElementsMatch(t, []uint16{1, 2}, *added)
	require.ElementsMatch(t, []uint16{1, 2}, *updated)

	pmt1b := buildPMT(1, 1, 0x101, []Stream{{PID: 0x101, Type: 0x1B}, {PID: 0x103, Type: 0x0F}}, false)
	ccPMT1b := uint8(0)
	feed(d, packetizeSection(0x100, &ccPMT1b, pmt1b))
	require.ElementsMatch(t, []uint16{1, 2, 1}, *updated)

	feed(d, makePacket(0x102, 0, []byte{5}, true))
	feed(d, makePacket(0x103, 0, []byte{6}, true))
	require.Len(t, sinks[1].packets, 3)
	require.Equal(t, byte(6), sinks[1].packets[2][4])

	pat2 := buildPATWithPrograms(1, 1, []patProgram{{Number: 1, PMTPID: 0x100}})
	ccPAT2 := uint8(0)
	feed(d, packetizeSection(pidPAT, &ccPAT2, pat2))
	require.ElementsMatch(t, []uint16{2}, *removed)

	before := len(sinks[2].packets)
	feed(d, makePacket(0x201, 0, []byte{7}, true))
	require.Len(t, sinks[2].packets, before)
}

func TestDemuxerEncrypted(t *testing.T) {
	d, sinks, added, _, _ := newTestDemuxer(t)

	pat := buildPATWithPrograms(1, 0, []patProgram{{Number: 1, PMTPID: 0x100}})
	pmt := buildPMT(1, 0, 0x101, []Stream{{PID: 0x101, Type: 0x1B}}, true)

	ccPAT := uint8(0)
	ccPMT := uint8(0)
	feed(d, packetizeSection(pidPAT, &ccPAT, pat))
	feed(d, packetizeSection(0x100, &ccPMT, pmt))
	feed(d, makePacket(0x101, 0, []byte{1}, true))

	require.ElementsMatch(t, []uint16{1}, *added)
	require.Empty(t, sinks[1].packets)
}
