package mpts

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPacketReader(t *testing.T) {
	pkts := [][]byte{
		makePacket(0x100, 0, []byte{1}, true),
		makePacket(0x101, 0, []byte{2}, true),
		makePacket(0x102, 0, []byte{3}, true),
	}

	stream := []byte{0x11, 0x22, 0x33}
	for _, pkt := range pkts {
		stream = append(stream, pkt...)
	}

	r := newPacketReader(bytes.NewReader(stream))

	for _, want := range pkts {
		got, err := r.Next()
		require.NoError(t, err)
		require.Equal(t, want, got)
	}

	_, err := r.Next()
	require.ErrorIs(t, err, io.EOF)
}

func TestPacketReaderResync(t *testing.T) {
	p1 := makePacket(0x100, 0, []byte{1}, true)
	p2 := makePacket(0x101, 0, []byte{2}, true)
	p3 := makePacket(0x102, 0, []byte{3}, true)
	p2[0] = 0

	stream := append(append(append([]byte{}, p1...), p2...), p3...)
	r := newPacketReader(bytes.NewReader(stream))

	got, err := r.Next()
	require.NoError(t, err)
	require.Equal(t, p1, got)

	got, err = r.Next()
	require.NoError(t, err)
	require.Equal(t, p3, got)
}

func TestOpenInputFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mux.ts")
	data := append(
		makePacket(0x100, 0, []byte{1}, true),
		makePacket(0x101, 0, []byte{2}, true)...,
	)
	require.NoError(t, os.WriteFile(path, data, 0o600))

	in, err := openInput("file://"+path, 0)
	require.NoError(t, err)
	defer func() { _ = in.Close() }()

	r := newPacketReader(in)

	got, err := r.Next()
	require.NoError(t, err)
	require.Equal(t, data[:PacketSize], got)
}

func TestOpenInputUDP(t *testing.T) {
	in, err := openInput("udp://127.0.0.1:0", 0)
	require.NoError(t, err)
	require.NoError(t, in.Close())
}

func TestOpenInputUnsupported(t *testing.T) {
	_, err := openInput("http://example.com", 0)
	require.Error(t, err)
}
