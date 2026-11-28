package mpts

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRemuxer(t *testing.T) {
	streams := []Stream{
		{PID: 0x101, Type: 0x1B},
		{PID: 0x102, Type: 0x0F},
	}
	pmt := buildPMT(10, 0, 0x101, streams, false)
	p := &Program{
		Number:     10,
		PMTPID:     0x100,
		PCRPID:     0x101,
		Streams:    streams,
		PMTSection: pmt,
	}

	var buf bytes.Buffer
	r := NewRemuxer(&buf, 1)
	require.NoError(t, r.Update(p))

	pkt := makePacket(0x101, 0, []byte{9}, true)
	r.WritePacket(pkt)
	require.Equal(t, pkt, buf.Bytes()[buf.Len()-PacketSize:])

	d, _, added, updated, _ := newTestDemuxer(t)
	feed(d, buf.Bytes())
	require.ElementsMatch(t, []uint16{10}, *added)
	require.ElementsMatch(t, []uint16{10}, *updated)

	programs := d.Programs()
	require.Len(t, programs, 1)
	require.Equal(t, uint16(10), programs[0].Number)
	require.Equal(t, uint16(0x101), programs[0].PCRPID)
	require.Equal(t, streams, programs[0].Streams)
}

func TestRemuxerContinuity(t *testing.T) {
	pmt := buildPMT(10, 0, 0x101, []Stream{{PID: 0x101, Type: 0x1B}}, false)
	p := &Program{
		Number:     10,
		PMTPID:     0x100,
		PCRPID:     0x101,
		Streams:    []Stream{{PID: 0x101, Type: 0x1B}},
		PMTSection: pmt,
	}

	var buf bytes.Buffer
	r := NewRemuxer(&buf, 1)
	require.NoError(t, r.Update(p))
	require.NoError(t, r.SendPSI())

	data := buf.Bytes()
	var patCCs []uint8

	for len(data) >= PacketSize {
		h, ok := parsePacketHeader(data[:PacketSize])
		require.True(t, ok)
		if h.pid == pidPAT {
			patCCs = append(patCCs, h.cc)
		}
		data = data[PacketSize:]
	}

	require.Len(t, patCCs, 2)
	require.NotEqual(t, patCCs[0], patCCs[1])
}

func TestRemuxerMultiPacketPMT(t *testing.T) {
	streams := make([]Stream, 60)
	for i := range streams {
		streams[i] = Stream{PID: uint16(0x100 + i), Type: 0x1B}
	}

	pmt := buildPMT(10, 0, 0x100, streams, false)
	require.Greater(t, len(pmt), PacketSize-4)

	p := &Program{
		Number:     10,
		PMTPID:     0x100,
		PCRPID:     0x100,
		Streams:    streams,
		PMTSection: pmt,
	}

	var buf bytes.Buffer
	r := NewRemuxer(&buf, 1)
	require.NoError(t, r.Update(p))

	d, _, _, _, _ := newTestDemuxer(t)
	feed(d, buf.Bytes())

	programs := d.Programs()
	require.Len(t, programs, 1)
	require.Equal(t, streams, programs[0].Streams)
}
