package mpts

import (
	"bufio"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bluenviron/mediamtx/internal/logger"
)

const (
	socketDialTimeout   = time.Second
	socketRetryPause    = 200 * time.Millisecond
	socketFlushInterval = 5 * time.Millisecond
	socketWriteTimeout  = 5 * time.Second
	socketWriteBuffer   = 64 * 1024
)

type socketSink struct {
	path    string
	logw    logger.Writer
	ch      chan []byte
	done    chan struct{}
	reset   chan struct{}
	wg      sync.WaitGroup
	pool    sync.Pool
	closed  atomic.Bool
	dropped atomic.Uint64

	connMu sync.Mutex
	conn   net.Conn
}

func newSocketSink(path string, queueSize int, logw logger.Writer) *socketSink {
	if queueSize <= 0 {
		queueSize = 256
	}

	s := &socketSink{
		path:  path,
		logw:  logw,
		ch:    make(chan []byte, queueSize),
		done:  make(chan struct{}),
		reset: make(chan struct{}, 1),
	}
	s.pool.New = func() any {
		return make([]byte, PacketSize)
	}

	s.wg.Add(1)
	go s.run()

	return s
}

func (s *socketSink) Write(p []byte) (int, error) {
	n := len(p)

	for len(p) >= PacketSize {
		s.WritePacket(p[:PacketSize])
		p = p[PacketSize:]
	}

	return n, nil
}

func (s *socketSink) WritePacket(pkt []byte) {
	if s.closed.Load() {
		return
	}

	buf := s.pool.Get().([]byte)
	copy(buf, pkt)

	select {
	case s.ch <- buf:
	default:
		s.pool.Put(buf)
		s.dropped.Add(1)
	}
}

func (s *socketSink) Reset() {
	if s.closed.Load() {
		return
	}

	select {
	case s.reset <- struct{}{}:
	default:
	}
}

func (s *socketSink) Dropped() uint64 {
	return s.dropped.Load()
}

func (s *socketSink) Close() {
	if !s.closed.CompareAndSwap(false, true) {
		return
	}

	close(s.done)

	s.connMu.Lock()
	if s.conn != nil {
		s.conn.Close()
	}
	s.connMu.Unlock()

	s.wg.Wait()
	s.drain()
}

func (s *socketSink) run() {
	defer s.wg.Done()

	for {
		if s.closed.Load() {
			return
		}

		conn, err := net.DialTimeout("unix", s.path, socketDialTimeout)
		if err != nil {
			if !s.wait(socketRetryPause) {
				return
			}
			continue
		}

		s.log(logger.Debug, "connected to %s", s.path)

		cont := s.session(conn)

		if !cont {
			return
		}
	}
}

func (s *socketSink) session(conn net.Conn) bool {
	defer conn.Close()

	s.setConn(conn)
	defer s.setConn(nil)

	bw := bufio.NewWriterSize(conn, socketWriteBuffer)
	ticker := time.NewTicker(socketFlushInterval)
	defer ticker.Stop()

	for {
		select {
		case <-s.done:
			conn.SetWriteDeadline(time.Now().Add(socketWriteTimeout))
			_ = bw.Flush()
			return false

		case <-s.reset:
			conn.SetWriteDeadline(time.Now().Add(socketWriteTimeout))
			_ = bw.Flush()
			return true

		case buf := <-s.ch:
			conn.SetWriteDeadline(time.Now().Add(socketWriteTimeout))
			_, err := bw.Write(buf)
			s.pool.Put(buf)
			if err != nil {
				return true
			}

		case <-ticker.C:
			conn.SetWriteDeadline(time.Now().Add(socketWriteTimeout))
			if err := bw.Flush(); err != nil {
				return true
			}
		}
	}
}

func (s *socketSink) setConn(conn net.Conn) {
	s.connMu.Lock()
	s.conn = conn
	s.connMu.Unlock()
}

func (s *socketSink) wait(d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()

	select {
	case <-s.done:
		return false
	case <-t.C:
		return true
	}
}

func (s *socketSink) drain() {
	for {
		select {
		case buf := <-s.ch:
			s.pool.Put(buf)
		default:
			return
		}
	}
}

func (s *socketSink) log(level logger.Level, format string, args ...any) {
	if s.logw != nil {
		s.logw.Log(level, format, args...)
	}
}
