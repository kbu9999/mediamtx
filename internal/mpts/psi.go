package mpts

import (
	"encoding/binary"
	"errors"
)

var errInvalidSection = errors.New("invalid PSI section")

type sectionAssembler struct {
	buf []byte
}

func (a *sectionAssembler) push(payload []byte, pusi bool, onSection func([]byte)) {
	if pusi {
		if len(payload) == 0 {
			return
		}

		pointer := int(payload[0])
		if 1+pointer > len(payload) {
			a.buf = a.buf[:0]
			return
		}

		if len(a.buf) != 0 && pointer != 0 {
			a.buf = append(a.buf, payload[1:1+pointer]...)
			a.emit(onSection)
		} else {
			a.buf = a.buf[:0]
		}

		a.buf = append(a.buf, payload[1+pointer:]...)
		a.emit(onSection)
		return
	}

	if len(a.buf) == 0 {
		return
	}

	a.buf = append(a.buf, payload...)
	a.emit(onSection)
}

func (a *sectionAssembler) emit(onSection func([]byte)) {
	for len(a.buf) >= 3 {
		sectionLength := int(a.buf[1]&0x0F)<<8 | int(a.buf[2])
		total := 3 + sectionLength
		if total > 4096 {
			a.buf = a.buf[:0]
			return
		}
		if len(a.buf) < total {
			return
		}

		section := make([]byte, total)
		copy(section, a.buf[:total])
		a.buf = a.buf[total:]
		onSection(section)
	}

	if len(a.buf) == 0 {
		a.buf = a.buf[:0]
	}
}

func crc32MPEG(data []byte) uint32 {
	crc := uint32(0xFFFFFFFF)

	for _, b := range data {
		crc ^= uint32(b) << 24
		for range 8 {
			if crc&0x80000000 != 0 {
				crc = crc<<1 ^ 0x04C11DB7
			} else {
				crc <<= 1
			}
		}
	}

	return crc
}

func sectionCRCValid(section []byte) bool {
	if len(section) < 4 {
		return false
	}

	want := binary.BigEndian.Uint32(section[len(section)-4:])
	return crc32MPEG(section[:len(section)-4]) == want
}

type patProgram struct {
	Number uint16
	PMTPID uint16
}

type patData struct {
	TransportStreamID uint16
	Version           uint8
	Programs          []patProgram
}

func parsePAT(section []byte) (*patData, error) {
	if len(section) < 12 || section[0] != 0x00 || section[1]&0x80 == 0 || !sectionCRCValid(section) {
		return nil, errInvalidSection
	}

	sectionLength := int(section[1]&0x0F)<<8 | int(section[2])
	if 3+sectionLength != len(section) {
		return nil, errInvalidSection
	}

	d := &patData{
		TransportStreamID: binary.BigEndian.Uint16(section[3:]),
		Version:           (section[5] >> 1) & 0x1F,
		Programs:          make([]patProgram, 0, (len(section)-12)/4),
	}

	for i := 8; i+4 <= len(section)-4; i += 4 {
		number := binary.BigEndian.Uint16(section[i:])
		if number == 0 {
			continue
		}

		d.Programs = append(d.Programs, patProgram{
			Number: number,
			PMTPID: binary.BigEndian.Uint16(section[i+2:]) & 0x1FFF,
		})
	}

	return d, nil
}

func buildPAT(transportStreamID uint16, version uint8, number uint16, pmtPID uint16) []byte {
	return buildPATWithPrograms(transportStreamID, version, []patProgram{{Number: number, PMTPID: pmtPID}})
}

func buildPATWithPrograms(transportStreamID uint16, version uint8, programs []patProgram) []byte {
	sectionLength := 5 + 4*len(programs) + 4
	section := make([]byte, 3+sectionLength)
	section[0] = 0x00
	section[1] = 0xB0 | byte(sectionLength>>8)&0x0F
	section[2] = byte(sectionLength)
	binary.BigEndian.PutUint16(section[3:], transportStreamID)
	section[5] = 0xC1 | (version&0x1F)<<1
	section[6] = 0
	section[7] = 0

	offset := 8
	for _, program := range programs {
		binary.BigEndian.PutUint16(section[offset:], program.Number)
		section[offset+2] = 0xE0 | byte(program.PMTPID>>8)&0x1F
		section[offset+3] = byte(program.PMTPID)
		offset += 4
	}

	binary.BigEndian.PutUint32(section[len(section)-4:], crc32MPEG(section[:len(section)-4]))

	return section
}

type pmtData struct {
	ProgramNumber uint16
	Version       uint8
	PCRPID        uint16
	Streams       []Stream
	Encrypted     bool
	Section       []byte
}

func parsePMT(section []byte) (*pmtData, error) {
	if len(section) < 12 || section[0] != 0x02 || section[1]&0x80 == 0 || !sectionCRCValid(section) {
		return nil, errInvalidSection
	}

	sectionLength := int(section[1]&0x0F)<<8 | int(section[2])
	if 3+sectionLength != len(section) {
		return nil, errInvalidSection
	}

	d := &pmtData{
		ProgramNumber: binary.BigEndian.Uint16(section[3:]),
		Version:       (section[5] >> 1) & 0x1F,
		PCRPID:        binary.BigEndian.Uint16(section[8:]) & 0x1FFF,
		Streams:       make([]Stream, 0, (len(section)-12)/5),
	}

	programInfoLength := int(section[10]&0x0F)<<8 | int(section[11])
	offset := 12
	if offset+programInfoLength > len(section)-4 {
		return nil, errInvalidSection
	}

	if hasCADescriptor(section[offset : offset+programInfoLength]) {
		d.Encrypted = true
	}
	offset += programInfoLength

	for offset+5 <= len(section)-4 {
		streamType := section[offset]
		pid := binary.BigEndian.Uint16(section[offset+1:]) & 0x1FFF
		esInfoLength := int(section[offset+3]&0x0F)<<8 | int(section[offset+4])
		offset += 5

		if offset+esInfoLength > len(section)-4 {
			return nil, errInvalidSection
		}

		if hasCADescriptor(section[offset : offset+esInfoLength]) {
			d.Encrypted = true
		}

		d.Streams = append(d.Streams, Stream{PID: pid, Type: streamType})
		offset += esInfoLength
	}

	d.Section = append([]byte(nil), section...)

	return d, nil
}

func hasCADescriptor(data []byte) bool {
	for len(data) >= 2 {
		tag := data[0]
		length := int(data[1])
		if 2+length > len(data) {
			return false
		}

		if tag == 0x09 {
			return true
		}

		data = data[2+length:]
	}

	return false
}
