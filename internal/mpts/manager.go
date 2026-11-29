package mpts

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bluenviron/mediamtx/internal/logger"
)

const (
	psiInterval           = 100 * time.Millisecond
	pathReconcileInterval = 5 * time.Second
	managerRetryPause     = time.Second
	defaultMPTSPrefix     = "mpts"
)

// PathManager creates and removes child paths.
type PathManager interface {
	AddPath(name, source string) error
	RemovePath(name string) error
}

// ManagerConfig is the configuration of a Manager.
type ManagerConfig struct {
	Name              string
	Source            string
	PathPrefix        string
	SocketDirectory   string
	IncludeEncrypted  bool
	ReadTimeout       time.Duration
	UDPReadBufferSize uint
	QueueSize         int
}

// Manager demultiplexes a MPTS and exposes one path per program.
type Manager struct {
	Config      ManagerConfig
	PathManager PathManager
	Logger      logger.Writer

	inputFactory func() (Input, error)

	inputMu sync.Mutex
	input   Input

	ctx        context.Context
	cancel     context.CancelFunc
	wg         sync.WaitGroup
	demuxer    *Demuxer
	outputs    map[uint16]*programOutput
	outputsMu  sync.Mutex
	connected  atomic.Bool
	reconnects atomic.Uint64
	pmtChanges atomic.Uint64
}

type programOutput struct {
	program    *Program
	sink       *socketSink
	remuxer    *Remuxer
	pathName   string
	pathSource string
	socketPath string
	pathAdded  bool
}

// ProgramStats contains runtime statistics of a program.
type ProgramStats struct {
	Number         uint16
	DroppedPackets uint64
}

// Stats contains runtime statistics of a Manager.
type Stats struct {
	Name         string
	Connected    bool
	Programs     int
	Reconnects   uint64
	PMTChanges   uint64
	ProgramStats []ProgramStats
}

// Start starts the manager.
func (m *Manager) Start() error {
	if m.Config.Source == "" {
		return fmt.Errorf("MPTS source is empty")
	}
	if m.PathManager == nil {
		return fmt.Errorf("MPTS path manager is nil")
	}

	if m.Config.SocketDirectory == "" {
		m.Config.SocketDirectory = filepath.Join(os.TempDir(), "mediamtx-mpts")
	}
	if m.Config.QueueSize == 0 {
		m.Config.QueueSize = 256
	}
	if m.Config.PathPrefix == "" {
		if m.Config.Name != "" {
			m.Config.PathPrefix = m.Config.Name
		} else {
			m.Config.PathPrefix = defaultMPTSPrefix
		}
	}
	m.Config.PathPrefix = sanitizePathPrefix(m.Config.PathPrefix)
	if m.Config.PathPrefix == "" {
		m.Config.PathPrefix = defaultMPTSPrefix
	}

	err := os.MkdirAll(m.Config.SocketDirectory, 0o700)
	if err != nil {
		return err
	}

	if m.inputFactory == nil {
		m.inputFactory = func() (Input, error) {
			return openInput(m.Config.Source, m.Config.UDPReadBufferSize)
		}
	}

	m.demuxer = NewDemuxer(DemuxerCallbacks{
		OnProgramAdded: func(p *Program) {
			m.log(logger.Debug, "program %d found", p.Number)
		},
		OnProgramUpdated: m.onProgramUpdated,
		OnProgramRemoved: m.onProgramRemoved,
	})
	m.outputs = make(map[uint16]*programOutput)
	m.ctx, m.cancel = context.WithCancel(context.Background())

	m.wg.Add(2)
	go m.readLoop()
	go m.tickLoop()

	return nil
}

// Close stops the manager.
func (m *Manager) Close() {
	if m.cancel != nil {
		m.cancel()
	}

	m.closeInput()
	m.wg.Wait()
	m.connected.Store(false)

	m.outputsMu.Lock()
	for number, output := range m.outputs {
		delete(m.outputs, number)
		output.program.SetSink(nil)
		output.sink.Close()
		if output.pathAdded {
			err := m.PathManager.RemovePath(output.pathName)
			if err != nil {
				m.log(logger.Warn, "unable to remove path %s: %v", output.pathName, err)
			}
		}
		os.Remove(output.socketPath)
	}
	m.outputsMu.Unlock()
}

func (m *Manager) readLoop() {
	defer m.wg.Done()

	first := true

	for {
		if m.ctx.Err() != nil {
			return
		}

		input, err := m.inputFactory()
		if err != nil {
			m.log(logger.Warn, "unable to open input: %v", err)
			if !m.wait(managerRetryPause) {
				return
			}
			continue
		}

		if !first {
			m.reconnects.Add(1)
		}
		first = false

		m.connected.Store(true)
		m.setInput(input)
		m.consume(input)
		m.setInput(nil)
		m.connected.Store(false)

		if m.ctx.Err() != nil {
			return
		}

		if !m.wait(managerRetryPause) {
			return
		}
	}
}

func (m *Manager) consume(input Input) {
	defer func() { _ = input.Close() }()

	reader := newPacketReader(input)

	for {
		if m.ctx.Err() != nil {
			return
		}

		if m.Config.ReadTimeout > 0 {
			_ = input.SetReadDeadline(time.Now().Add(m.Config.ReadTimeout))
		}

		pkt, err := reader.Next()
		if err != nil {
			if m.ctx.Err() != nil {
				return
			}

			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				continue
			}

			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrClosedPipe) || errors.Is(err, os.ErrClosed) {
				m.log(logger.Warn, "input closed: %v", err)
				return
			}

			m.log(logger.Warn, "input error: %v", err)
			return
		}

		m.demuxer.ProcessPacket(pkt)
	}
}

func (m *Manager) wait(d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()

	select {
	case <-m.ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func (m *Manager) tickLoop() {
	defer m.wg.Done()

	psiTicker := time.NewTicker(psiInterval)
	defer psiTicker.Stop()
	reconcileTicker := time.NewTicker(pathReconcileInterval)
	defer reconcileTicker.Stop()

	for {
		select {
		case <-m.ctx.Done():
			return

		case <-psiTicker.C:
			m.outputsMu.Lock()
			for _, output := range m.outputs {
				err := output.remuxer.SendPSI()
				if err != nil {
					m.log(logger.Warn, "unable to send PSI of program %d: %v", output.program.Number, err)
				}
			}
			m.outputsMu.Unlock()

		case <-reconcileTicker.C:
			m.reconcilePaths()
		}
	}
}

func (m *Manager) reconcilePaths() {
	m.outputsMu.Lock()
	defer m.outputsMu.Unlock()

	for _, output := range m.outputs {
		err := m.PathManager.AddPath(output.pathName, output.pathSource)
		if err != nil {
			m.log(logger.Warn, "unable to add path %s: %v", output.pathName, err)
			output.pathAdded = false
			continue
		}

		output.pathAdded = true
	}
}

func (m *Manager) onProgramUpdated(p *Program) {
	m.outputsMu.Lock()
	defer m.outputsMu.Unlock()

	if p.Encrypted && !m.Config.IncludeEncrypted {
		m.log(logger.Info, "program %d is encrypted, skipping", p.Number)
		m.removeOutputLocked(p.Number)
		return
	}

	if output, ok := m.outputs[p.Number]; ok {
		m.pmtChanges.Add(1)

		output.program = p
		err := output.remuxer.Update(p)
		if err != nil {
			m.log(logger.Warn, "unable to update program %d: %v", p.Number, err)
		}
		output.sink.Reset()
		return
	}

	m.createOutputLocked(p)
}

func (m *Manager) onProgramRemoved(p *Program) {
	m.outputsMu.Lock()
	defer m.outputsMu.Unlock()

	m.removeOutputLocked(p.Number)
}

func (m *Manager) createOutputLocked(p *Program) {
	pathName := m.Config.PathPrefix + "/" + strconv.Itoa(int(p.Number))
	socketName := strings.ReplaceAll(m.Config.PathPrefix, "/", "_") + "-" + strconv.Itoa(int(p.Number)) + ".sock"
	socketPath := filepath.Join(m.Config.SocketDirectory, socketName)
	pathSource := "unix+mpegts://" + socketPath

	sink := newSocketSink(socketPath, m.Config.QueueSize, m.Logger)
	remuxer := NewRemuxer(sink, m.demuxer.TransportStreamID())

	output := &programOutput{
		program:    p,
		sink:       sink,
		remuxer:    remuxer,
		pathName:   pathName,
		pathSource: pathSource,
		socketPath: socketPath,
	}
	m.outputs[p.Number] = output
	p.SetSink(sink)

	err := remuxer.Update(p)
	if err != nil {
		m.log(logger.Warn, "unable to initialize program %d: %v", p.Number, err)
	}

	err = m.PathManager.AddPath(pathName, pathSource)
	if err != nil {
		m.log(logger.Warn, "unable to add path %s: %v", pathName, err)
		return
	}

	output.pathAdded = true
}

func (m *Manager) removeOutputLocked(number uint16) {
	output, ok := m.outputs[number]
	if !ok {
		return
	}

	delete(m.outputs, number)

	output.program.SetSink(nil)
	output.sink.Close()

	if output.pathAdded {
		err := m.PathManager.RemovePath(output.pathName)
		if err != nil {
			m.log(logger.Warn, "unable to remove path %s: %v", output.pathName, err)
		}
	}

	os.Remove(output.socketPath)
}

func (m *Manager) setInput(input Input) {
	m.inputMu.Lock()
	m.input = input
	m.inputMu.Unlock()
}

func (m *Manager) closeInput() {
	m.inputMu.Lock()
	if m.input != nil {
		_ = m.input.Close()
		m.input = nil
	}
	m.inputMu.Unlock()
}

func (m *Manager) log(level logger.Level, format string, args ...any) {
	if m.Logger != nil {
		m.Logger.Log(level, format, args...)
	}
}

func sanitizePathPrefix(in string) string {
	var b strings.Builder

	for _, r := range in {
		switch {
		case r >= 'a' && r <= 'z',
			r >= 'A' && r <= 'Z',
			r >= '0' && r <= '9',
			r == '_',
			r == '-',
			r == '.',
			r == '/':
			b.WriteRune(r)

		default:
			b.WriteByte('_')
		}
	}

	return strings.Trim(b.String(), "/")
}

// Stats returns runtime statistics of the manager.
func (m *Manager) Stats() Stats {
	m.outputsMu.Lock()
	defer m.outputsMu.Unlock()

	stats := Stats{
		Name:         m.Config.Name,
		Connected:    m.connected.Load(),
		Programs:     len(m.outputs),
		Reconnects:   m.reconnects.Load(),
		PMTChanges:   m.pmtChanges.Load(),
		ProgramStats: make([]ProgramStats, 0, len(m.outputs)),
	}

	for _, output := range m.outputs {
		stats.ProgramStats = append(stats.ProgramStats, ProgramStats{
			Number:         output.program.Number,
			DroppedPackets: output.sink.Dropped(),
		})
	}

	sort.Slice(stats.ProgramStats, func(i, j int) bool {
		return stats.ProgramStats[i].Number < stats.ProgramStats[j].Number
	})

	return stats
}
