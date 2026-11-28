package mpts

import (
	"fmt"
	"io"
	"net/url"
	"os"
	"time"

	"github.com/bluenviron/mediamtx/internal/protocols/udp"
)

const readBufferSize = 64 * 1024

// Input is a MPEG-TS byte source.
type Input interface {
	io.Reader
	SetReadDeadline(time.Time) error
	Close() error
}

type fileInput struct {
	*os.File
}

func (*fileInput) SetReadDeadline(time.Time) error {
	return nil
}

func openInput(source string, udpReadBufferSize uint) (Input, error) {
	u, err := url.Parse(source)
	if err != nil {
		return nil, err
	}

	switch u.Scheme {
	case "udp":
		params := udp.URLToParams(u)
		l := &udp.Listener{
			Address:           params.Address,
			Source:            params.Source,
			IntfName:          params.IntfName,
			UDPReadBufferSize: int(udpReadBufferSize),
		}

		err = l.Initialize()
		if err != nil {
			return nil, err
		}

		return l, nil

	case "file":
		path := u.Path
		if path == "" {
			path = u.Opaque
		}
		if path == "" {
			return nil, fmt.Errorf("invalid MPTS file source")
		}

		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}

		return &fileInput{File: f}, nil

	default:
		return nil, fmt.Errorf("unsupported MPTS source scheme %q", u.Scheme)
	}
}

type packetReader struct {
	src     io.Reader
	readBuf []byte
	buf     []byte
}

func newPacketReader(src io.Reader) *packetReader {
	return &packetReader{
		src:     src,
		readBuf: make([]byte, readBufferSize),
	}
}

func (r *packetReader) Next() ([]byte, error) {
	for {
		if len(r.buf) >= PacketSize {
			if offset := r.findSync(); offset >= 0 {
				if offset > 0 {
					r.buf = r.buf[offset:]
				}

				pkt := r.buf[:PacketSize]
				r.buf = r.buf[PacketSize:]
				return pkt, nil
			}

			if len(r.buf) >= 2*PacketSize {
				r.buf = r.buf[len(r.buf)-(PacketSize-1):]
			}
		}

		n, err := r.src.Read(r.readBuf)
		if n > 0 {
			r.buf = append(r.buf, r.readBuf[:n]...)
		}

		if err != nil {
			if len(r.buf) >= PacketSize {
				continue
			}

			return nil, err
		}
	}
}

func (r *packetReader) findSync() int {
	if r.buf[0] == syncByte {
		return 0
	}

	limit := len(r.buf) - PacketSize

	for offset := 1; offset <= limit; offset++ {
		if r.buf[offset] != syncByte {
			continue
		}

		if offset+2*PacketSize <= len(r.buf) {
			if r.buf[offset+PacketSize] == syncByte {
				return offset
			}
			continue
		}

		if offset+PacketSize == len(r.buf) {
			return offset
		}
	}

	return -1
}
