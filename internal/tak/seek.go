// SPDX-License-Identifier: MPL-2.0
package tak

import (
	"io"
	"sort"
)

// Independent frames can restart after a validated payload CRC. Count logical
// bytes, not the reader's physical cursor (which includes buffered lookahead).
type point struct {
	frame, offset int64
	index         int
}

// ConfigureIndex is called before the first audio block. A single entry
// preserves only the mandatory origin on pipes and tiny budgets.
func (s *Stream) ConfigureIndex(limit, scale int) {
	s.limit, s.stride = limit, scale
	s.points = s.points[:0]
	s.record()
}

func (s *Stream) record() {
	if s.limit == 1 && len(s.points) > 0 {
		return
	}
	if s.index%s.stride != 0 || len(s.points) > 0 && s.pos <= s.points[len(s.points)-1].frame {
		return
	}
	if len(s.points) == s.limit {
		half := s.limit / 2
		for j := 0; j < half; j++ {
			s.points[j] = s.points[2*j]
		}
		s.points = s.points[:half]
		s.stride *= 2
	}
	s.points = append(s.points, point{s.pos, s.b.offset, s.index})
}
func (s *Stream) Locate(src io.ReadSeeker, origin, target int64) error {
	i := sort.Search(len(s.points), func(i int) bool { return s.points[i].frame > target }) - 1
	p := s.points[i]
	if _, e := src.Seek(origin+p.offset, io.SeekStart); e != nil {
		return e
	}
	s.b.src.Reset(src)
	s.b = bits{src: s.b.src, crc: 0xb704ce, offset: p.offset}
	s.index, s.pos, s.pending, s.done, s.err = p.index, p.frame, nil, false, nil
	for s.pos < target {
		if e := s.next(); e != nil {
			s.err = e
			return e
		}
		if s.pos <= target {
			s.pending = nil
			continue
		}
		remaining := int(s.pos-target) * s.Channels * (s.Depth / 8)
		s.pending = s.pending[len(s.pending)-remaining:]
	}
	return nil
}
