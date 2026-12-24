package layer3

import (
	"io"
	"math"
	"sort"
)

type point struct {
	offset, position int64
	saved            int
	reservoir        [511]byte
}

func (r *frameHeader) TotalFrames() int64 {
	if r.stop <= 0 {
		return -1
	}
	return r.stop - r.skip
}

type seekIndex struct {
	source io.ReadSeeker
	offset int64
	points []point
	stride int64
	limit  int
}

func (r *Reader) EnableSeek(src io.ReadSeeker, pos int64) {
	base := pos - int64(r.size)
	if base < 0 {
		return
	}
	r.index = &seekIndex{source: src, offset: base, limit: 128, stride: 48 * 576 * int64(r.granules), points: []point{{offset: base}}}
}
func (r *Reader) ConfigureIndex(limit, scale int) {
	if r.index != nil {
		r.index.limit = limit
		r.index.stride = r.index.stride * int64(scale) / 4
	}
}
func (r *Reader) record() {
	s := r.index
	if s.limit > 1 && r.position-s.points[len(s.points)-1].position >= s.stride {
		// Preserve frame zero while thinning the reservoir history.
		if len(s.points) == s.limit {
			for i := 1; i < s.limit/2; i++ {
				s.points[i] = s.points[2*i]
			}
			s.points = s.points[:s.limit/2]
			s.stride *= 2
		}
		p := point{offset: s.offset, position: r.position, saved: r.saved}
		copy(p.reservoir[:], r.storage[:r.saved])
		// Grow in small slabs rather than doubling half-kilobyte entries.
		if len(s.points) == cap(s.points) {
			capacity := (len(s.points)/8 + 1) * 8
			if capacity > s.limit {
				capacity = s.limit
			}
			next := make([]point, len(s.points), capacity)
			copy(next, s.points)
			s.points = next
		}
		s.points = append(s.points, p)
	}
	s.offset += int64(r.size)
}

// Reconstruct overlap-add and synthesis history by decoding two granules
// before the requested sample. Each checkpoint carries its own reservoir.
func (r *Reader) SeekFrame(frame int64) error {
	if r.index == nil || frame < 0 || frame > math.MaxInt64-r.skip || r.stop > 0 && frame > r.stop-r.skip {
		return ErrRange
	}
	target := frame + r.skip
	s := r.index
	i := sort.Search(len(s.points), func(i int) bool { return s.points[i].position > target-1152 }) - 1
	if i < 0 {
		i = 0
	}
	p := s.points[i]
	if _, err := s.source.Seek(p.offset, io.SeekStart); err != nil {
		return err
	}
	r.src = s.source
	s.offset = p.offset
	r.position = p.position
	r.saved = p.saved
	copy(r.storage[:], p.reservoir[:p.saved])
	r.filters = [2]filter{}
	r.size = 0
	r.ready = nil
	r.pending = nil
	r.err = nil
	// Main data history is just the last 511 bytes, independent of the
	// Huffman and synthesis stages. Keep two granules of real preroll.
	span := int64(576 * r.granules)
	for target-r.position >= 1152+span {
		if err := r.load(false); err != nil {
			r.err = err
			if err == io.EOF {
				return ErrRange
			}
			return err
		}
		r.record()
		n := r.saved + copy(r.storage[r.saved:], r.packet[r.side:r.size-4])
		r.saveReservoir(n)
		r.position += span
		r.size = 0
	}
	for r.position < target {
		if err := r.next(); err != nil {
			r.err = err
			if err == io.EOF {
				return ErrRange
			}
			return err
		}
	}
	end := r.position
	if r.stop > 0 && end > r.stop {
		end = r.stop
	}
	keep := int(end-target) * r.Channels
	if r.floats != nil {
		r.pending = r.pending[len(r.pending)-keep:]
	} else {
		r.ready = r.ready[len(r.ready)-2*keep:]
	}
	return nil
}
