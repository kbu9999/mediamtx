package mpts

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCRC32MPEG(t *testing.T) {
	section := buildPAT(1, 0, 10, 0x100)
	require.True(t, sectionCRCValid(section))

	section[len(section)-1] ^= 0xFF
	require.False(t, sectionCRCValid(section))
}

func TestParsePAT(t *testing.T) {
	pat, err := parsePAT(buildPAT(7, 3, 10, 0x100))
	require.NoError(t, err)
	require.Equal(t, uint16(7), pat.TransportStreamID)
	require.Equal(t, uint8(3), pat.Version)
	require.Equal(t, []patProgram{{Number: 10, PMTPID: 0x100}}, pat.Programs)

	bad := buildPAT(7, 3, 10, 0x100)
	bad[len(bad)-1] ^= 0xFF
	_, err = parsePAT(bad)
	require.Error(t, err)
}

func TestParsePMT(t *testing.T) {
	streams := []Stream{
		{PID: 0x101, Type: 0x1B},
		{PID: 0x102, Type: 0x0F},
	}
	section := buildPMT(10, 4, 0x101, streams, false)

	pmt, err := parsePMT(section)
	require.NoError(t, err)
	require.Equal(t, uint16(10), pmt.ProgramNumber)
	require.Equal(t, uint8(4), pmt.Version)
	require.Equal(t, uint16(0x101), pmt.PCRPID)
	require.Equal(t, streams, pmt.Streams)
	require.False(t, pmt.Encrypted)
	require.Equal(t, section, pmt.Section)

	pmt, err = parsePMT(buildPMT(10, 4, 0x101, streams, true))
	require.NoError(t, err)
	require.True(t, pmt.Encrypted)
}

func TestSectionAssemblerMultiPacket(t *testing.T) {
	streams := make([]Stream, 60)
	for i := range streams {
		streams[i] = Stream{PID: uint16(0x100 + i), Type: 0x1B}
	}

	section := buildPMT(10, 0, 0x100, streams, false)
	require.Greater(t, len(section), PacketSize-4)

	cc := uint8(0)
	data := packetizeSection(0x100, &cc, section)
	require.Greater(t, len(data), PacketSize)

	var got [][]byte
	a := &sectionAssembler{}

	for len(data) > 0 {
		pkt := data[:PacketSize]
		data = data[PacketSize:]

		h, ok := parsePacketHeader(pkt)
		require.True(t, ok)

		a.push(packetPayload(pkt, h), h.pusi, func(s []byte) {
			got = append(got, s)
		})
	}

	require.Len(t, got, 1)
	require.True(t, bytes.Equal(section, got[0]))
}
