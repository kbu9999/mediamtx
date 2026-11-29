package mpts

import (
	"io"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediamtx/internal/test"
)

type loopInput struct {
	data   []byte
	pos    int
	delay  time.Duration
	closed atomic.Bool
}

func (l *loopInput) Read(p []byte) (int, error) {
	if l.closed.Load() {
		return 0, io.EOF
	}

	if l.pos == 0 {
		time.Sleep(l.delay)
	}

	n := copy(p, l.data[l.pos:])
	l.pos += n
	if l.pos >= len(l.data) {
		l.pos = 0
	}

	return n, nil
}

func (*loopInput) SetReadDeadline(time.Time) error {
	return nil
}

func (l *loopInput) Close() error {
	l.closed.Store(true)
	return nil
}

func TestManagerSoak(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}

	cc := uint8(0)
	pat := buildPATWithPrograms(1, 0, []patProgram{
		{Number: 1, PMTPID: 0x100},
		{Number: 2, PMTPID: 0x200},
	})
	pmt1 := buildPMT(1, 0, 0x101, []Stream{{PID: 0x101, Type: 0x1B}, {PID: 0x102, Type: 0x0F}}, false)
	pmt2 := buildPMT(2, 0, 0x201, []Stream{{PID: 0x201, Type: 0x1B}, {PID: 0x202, Type: 0x0F}}, false)

	data := append(packetizeSection(pidPAT, &cc, pat), packetizeSection(0x100, &cc, pmt1)...)
	data = append(data, packetizeSection(0x200, &cc, pmt2)...)
	for range 10 {
		data = append(data, makePacket(0x101, 0, []byte{1}, true)...)
		data = append(data, makePacket(0x102, 0, []byte{2}, true)...)
		data = append(data, makePacket(0x201, 0, []byte{3}, true)...)
		data = append(data, makePacket(0x202, 0, []byte{4}, true)...)
	}

	input := &loopInput{
		data:  data,
		delay: 10 * time.Millisecond,
	}

	pathManager := newFakePathManager()

	m := &Manager{
		Config: ManagerConfig{
			Name:            "test",
			Source:          "file://unused",
			PathPrefix:      "test",
			SocketDirectory: t.TempDir(),
			QueueSize:       16,
		},
		PathManager: pathManager,
		Logger:      test.NilLogger,
		inputFactory: func() (Input, error) {
			return input, nil
		},
	}

	require.NoError(t, m.Start())
	defer m.Close()

	require.Eventually(t, func() bool {
		return len(pathManager.snapshot()) == 2
	}, 5*time.Second, 10*time.Millisecond)

	time.Sleep(3 * time.Second)

	require.Len(t, pathManager.snapshot(), 2)
	require.Empty(t, pathManager.removedPaths())
}
