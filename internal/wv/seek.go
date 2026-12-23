package wv

import (
	"io"
	"math"
)

type location struct{ frame, offset int64 }
type blockIndex struct {
	points []location
	count  int
	stride int64
}

// EnableIndex is only called for seekable sources. Offset zero is implicit.
func (s *Stream) EnableIndex(limit, scale int) {
	s.index = &blockIndex{points: make([]location, limit), stride: int64(s.Rate) * int64(scale) / 4}
}

func (s *Stream) advance() {
	idx := s.index
	if idx != nil && len(idx.points) > 1 {
		var last int64
		if idx.count > 0 {
			last = idx.points[idx.count-1].frame
		}
		if s.position-last >= idx.stride {
			if idx.count == len(idx.points) {
				idx.count /= 2
				for i := 0; i < idx.count; i++ {
					idx.points[i] = idx.points[2*i+1]
				}
				idx.stride *= 2
			}
			idx.points[idx.count] = location{s.position, s.offset}
			idx.count++
		}
	}
	s.position += int64(le.Uint32(s.header[20:]))
	s.offset += 8 + int64(le.Uint32(s.header[4:]))
}

// SeekFrame scans validated headers, not residuals, up to the target block.
// As with sequential reads, only blocks actually decoded have their CRC checked.
func (s *Stream) SeekFrame(src io.ReadSeeker, origin, target int64) (err error) {
	var start location
	for _, p := range s.index.points[:s.index.count] {
		if p.frame > target {
			break
		}
		start = p
	}
	// A failed seek must not expose stale PCM or let Read consume a partial block.
	s.src, s.position, s.offset, s.data, s.err = src, start.frame, start.offset, nil, nil
	defer func() { s.err = err }()
	for {
		if s.offset > math.MaxInt64-origin {
			return invalid
		}
		if _, err := src.Seek(origin+s.offset, io.SeekStart); err != nil {
			return err
		}
		if err := s.readHeader(); err != nil {
			return err
		}
		end := s.position + int64(le.Uint32(s.header[20:]))
		if target < end || target == end && (s.Frames < 0 || target == s.Frames) {
			skip := int(target-s.position) * s.Channels * (s.Depth / 8)
			if err := s.decodeBlock(); err != nil {
				return err
			}
			s.data = s.data[skip:]
			return nil
		}
		s.advance()
	}
}
