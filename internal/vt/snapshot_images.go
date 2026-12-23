package vt

import (
	"encoding/binary"
	"io"
)

// The framing of a libghostty snapshot: an envelope, then records of a tag, a
// payload length, a checksum and the payload. A decoder skips missing
// optional records, which the Kitty graphics ones are.
const (
	snapshotEnvelope = 10
	recordHeader     = 10
	tagImageStorage  = 8
	tagImagePlaces   = 10
)

// imageStripper passes a snapshot on without its images, so that they never
// make it too large to be saved.
type imageStripper struct {
	w io.Writer
	// head collects the envelope or the next record header.
	head      []byte
	enveloped bool
	// left is the payload still to come, drop whether to discard it.
	left int
	drop bool
}

func (s *imageStripper) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		if s.left > 0 {
			part := p[:min(s.left, len(p))]
			s.left, p = s.left-len(part), p[len(part):]
			if !s.drop {
				if _, err := s.w.Write(part); err != nil {
					return 0, err
				}
			}
			continue
		}
		need := recordHeader
		if !s.enveloped {
			need = snapshotEnvelope
		}
		k := min(need-len(s.head), len(p))
		s.head, p = append(s.head, p[:k]...), p[k:]
		if len(s.head) < need {
			break
		}
		if err := s.header(); err != nil {
			return 0, err
		}
	}
	return n, nil
}

func (s *imageStripper) header() error {
	s.drop = false
	if s.enveloped {
		tag := binary.LittleEndian.Uint16(s.head)
		s.left = int(binary.LittleEndian.Uint32(s.head[2:]))
		s.drop = tag >= tagImageStorage && tag <= tagImagePlaces
	}
	s.enveloped = true
	var err error
	if !s.drop {
		_, err = s.w.Write(s.head)
	}
	s.head = s.head[:0]
	return err
}
