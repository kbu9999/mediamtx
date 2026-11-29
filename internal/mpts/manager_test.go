package mpts

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediamtx/internal/test"
)

type fakePathManager struct {
	mu      sync.Mutex
	paths   map[string]string
	removed []string
}

func newFakePathManager() *fakePathManager {
	return &fakePathManager{
		paths: make(map[string]string),
	}
}

func (f *fakePathManager) AddPath(name, source string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.paths[name] = source
	return nil
}

func (f *fakePathManager) RemovePath(name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	delete(f.paths, name)
	f.removed = append(f.removed, name)
	return nil
}

func (f *fakePathManager) snapshot() map[string]string {
	f.mu.Lock()
	defer f.mu.Unlock()

	out := make(map[string]string, len(f.paths))
	for name, source := range f.paths {
		out[name] = source
	}
	return out
}

func (f *fakePathManager) removedPaths() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.removed...)
}

type pipeInput struct {
	r *io.PipeReader
	w *io.PipeWriter
}

func newPipeInput() *pipeInput {
	r, w := io.Pipe()
	return &pipeInput{r: r, w: w}
}

func (p *pipeInput) Read(b []byte) (int, error) {
	return p.r.Read(b)
}

func (p *pipeInput) SetReadDeadline(time.Time) error {
	return nil
}

func (p *pipeInput) Close() error {
	return p.r.Close()
}

func TestManager(t *testing.T) {
	pathManager := newFakePathManager()
	input := newPipeInput()

	m := &Manager{
		Config: ManagerConfig{
			Name:            "test",
			Source:          "file://unused",
			PathPrefix:      "test",
			SocketDirectory: t.TempDir(),
			QueueSize:       16,
			ReadTimeout:     time.Second,
		},
		PathManager: pathManager,
		Logger:      test.NilLogger,
		inputFactory: func() (Input, error) {
			return input, nil
		},
	}

	require.NoError(t, m.Start())

	write := func(data []byte) {
		_, err := input.w.Write(data)
		require.NoError(t, err)
	}

	cc := uint8(0)
	pat := buildPATWithPrograms(1, 0, []patProgram{{Number: 1, PMTPID: 0x100}, {Number: 2, PMTPID: 0x200}})
	pmt1 := buildPMT(1, 0, 0x101, []Stream{{PID: 0x101, Type: 0x1B}, {PID: 0x102, Type: 0x0F}}, false)
	pmt2 := buildPMT(2, 0, 0x201, []Stream{{PID: 0x201, Type: 0x1B}, {PID: 0x202, Type: 0x0F}}, false)

	write(packetizeSection(pidPAT, &cc, pat))
	write(packetizeSection(0x100, &cc, pmt1))
	write(packetizeSection(0x200, &cc, pmt2))

	require.Eventually(t, func() bool {
		return len(pathManager.snapshot()) == 2
	}, 5*time.Second, 10*time.Millisecond)

	paths := pathManager.snapshot()
	require.Contains(t, paths, "test/1")
	require.Contains(t, paths, "test/2")
	require.True(t, strings.HasPrefix(paths["test/1"], "unix+mpegts://"))
	require.True(t, strings.HasPrefix(paths["test/2"], "unix+mpegts://"))

	stats := m.Stats()
	require.Equal(t, "test", stats.Name)
	require.Equal(t, 2, stats.Programs)
	require.True(t, stats.Connected)
	require.Zero(t, stats.Reconnects)

	pat2 := buildPATWithPrograms(1, 1, []patProgram{{Number: 1, PMTPID: 0x100}})
	write(packetizeSection(pidPAT, &cc, pat2))

	require.Eventually(t, func() bool {
		_, ok := pathManager.snapshot()["test/2"]
		return !ok
	}, 5*time.Second, 10*time.Millisecond)

	pmt1b := buildPMT(1, 1, 0x101, []Stream{{PID: 0x101, Type: 0x1B}, {PID: 0x103, Type: 0x0F}}, false)
	write(packetizeSection(0x100, &cc, pmt1b))

	require.Eventually(t, func() bool {
		return m.Stats().PMTChanges == 1
	}, time.Second, 10*time.Millisecond)
	require.Contains(t, pathManager.snapshot(), "test/1")

	m.Close()

	require.Contains(t, pathManager.removedPaths(), "test/1")
	require.NoError(t, input.w.Close())
}

type readerInput struct {
	*bytes.Reader
}

func (*readerInput) SetReadDeadline(time.Time) error {
	return nil
}

func (*readerInput) Close() error {
	return nil
}

func TestManagerRetriesInput(t *testing.T) {
	pathManager := newFakePathManager()

	cc := uint8(0)
	pat := buildPATWithPrograms(1, 0, []patProgram{{Number: 1, PMTPID: 0x100}})
	pmt := buildPMT(1, 0, 0x101, []Stream{{PID: 0x101, Type: 0x1B}}, false)
	data := append(
		packetizeSection(pidPAT, &cc, pat),
		packetizeSection(0x100, &cc, pmt)...,
	)

	attempts := 0
	m := &Manager{
		Config: ManagerConfig{
			Name:            "test",
			Source:          "file://unused",
			PathPrefix:      "test",
			SocketDirectory: t.TempDir(),
			QueueSize:       16,
			ReadTimeout:     time.Second,
		},
		PathManager: pathManager,
		Logger:      test.NilLogger,
		inputFactory: func() (Input, error) {
			attempts++
			if attempts == 1 {
				return nil, errors.New("not ready")
			}
			return &readerInput{Reader: bytes.NewReader(data)}, nil
		},
	}

	require.NoError(t, m.Start())
	defer m.Close()

	require.Eventually(t, func() bool {
		return len(pathManager.snapshot()) == 1
	}, 5*time.Second, 10*time.Millisecond)
}
