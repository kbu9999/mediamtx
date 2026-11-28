package mpts

import (
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediamtx/internal/test"
)

type unixTestServer struct {
	l        net.Listener
	packets  chan []byte
	done     chan struct{}
	stopOnce sync.Once
	connMu   sync.Mutex
	conn     net.Conn
}

func startUnixTestServer(t *testing.T, path string) *unixTestServer {
	t.Helper()

	os.Remove(path)

	l, err := net.Listen("unix", path)
	require.NoError(t, err)

	s := &unixTestServer{
		l:       l,
		packets: make(chan []byte, 8),
		done:    make(chan struct{}),
	}

	go s.run()

	return s
}

func (s *unixTestServer) run() {
	defer s.close()

	conn, err := s.l.Accept()
	if err != nil {
		return
	}

	s.connMu.Lock()
	s.conn = conn
	s.connMu.Unlock()

	for {
		buf := make([]byte, PacketSize)
		_, err = io.ReadFull(conn, buf)
		if err != nil {
			return
		}

		select {
		case s.packets <- buf:
		case <-s.done:
			return
		}
	}
}

func (s *unixTestServer) close() {
	s.l.Close()

	s.connMu.Lock()
	if s.conn != nil {
		s.conn.Close()
	}
	s.connMu.Unlock()
}

func (s *unixTestServer) Stop() {
	s.stopOnce.Do(func() {
		close(s.done)
		s.close()
	})
}

func receivePacket(t *testing.T, ch <-chan []byte) []byte {
	t.Helper()

	select {
	case pkt := <-ch:
		return pkt
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for packet")
		return nil
	}
}

func TestSocketSink(t *testing.T) {
	path := filepath.Join(t.TempDir(), "channel.sock")

	srv := startUnixTestServer(t, path)
	sink := newSocketSink(path, 16, test.NilLogger)

	pkt1 := makePacket(0x101, 0, []byte{1}, true)
	sink.WritePacket(pkt1)
	require.Equal(t, pkt1, receivePacket(t, srv.packets))

	srv.Stop()
	sink.Reset()
	os.Remove(path)

	srv2 := startUnixTestServer(t, path)
	defer srv2.Stop()

	pkt2 := makePacket(0x102, 0, []byte{2}, true)
	sink.WritePacket(pkt2)
	require.Equal(t, pkt2, receivePacket(t, srv2.packets))

	sink.Close()
}
