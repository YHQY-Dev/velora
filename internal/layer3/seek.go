package layer3

import (
	"io"
	"math"
	"sort"

	"github.com/YHQY-Dev/velora/v2/internal/scan"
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
	source   *scan.Cursor
	buffered bool
	offset   int64
	origin   int64
	blocks   [][]point
	count    int
	last     int64
	stride   int64
	limit    int
}

func (r *Reader) EnableSeek(src io.ReadSeeker, pos int64) {
	base := pos - int64(r.size)
	if base < 0 {
		return
	}
	r.index = &seekIndex{source: scan.New(src, src), offset: base, limit: 128, stride: 48 * 576 * int64(r.granules), origin: base}
}
func (r *Reader) ConfigureIndex(limit, scale int) {
	if r.index != nil {
		r.index.limit = limit
		r.index.stride = r.index.stride * int64(scale) / 4
	}
}

// Fifteen reservoir snapshots fit in an 8 KiB allocation. The origin
// has no reservoir and is stored separately, but counts toward limit.
const blockPoints = 15

func (s *seekIndex) at(i int) *point { return &s.blocks[i/blockPoints][i%blockPoints] }

func (s *seekIndex) add(r *Reader) {
	if s.count == s.limit-1 {
		// Keep logical checkpoints 2,4,...; reuse the vacated slots.
		s.count /= 2
		for i := 0; i < s.count; i++ {
			*s.at(i) = *s.at(2*i + 1)
		}
		s.stride *= 2
	}
	if s.count == len(s.blocks)*blockPoints {
		n := s.limit - 1 - s.count
		if n > blockPoints {
			n = blockPoints
		}
		if s.blocks == nil {
			s.blocks = make([][]point, 0, (s.limit-2)/blockPoints+1)
		}
		s.blocks = append(s.blocks, make([]point, n))
	}
	p := s.at(s.count)
	p.offset, p.position, p.saved = s.offset, r.position, r.saved
	copy(p.reservoir[:], r.storage[:r.saved])
	s.count++
	s.last = r.position
}

func (r *Reader) record() {
	s := r.index
	if s.limit > 1 && r.position-s.last >= s.stride {
		s.add(r)
	}
	s.offset += int64(r.size)
	// The first frame consumed any detection prefix. Once a sustained
	// read is established, batch header and payload reads through the
	// same cursor used for long seeks. Offsets count coded bytes only.
	if !s.buffered && (r.stop > 8*int64(r.Rate) || r.position >= 8*int64(r.Rate)) {
		s.buffered = true
		s.source.Enable()
		r.src = s.source
	}
}

// Reconstruct overlap-add and synthesis history by decoding two granules
// before the requested sample. Each checkpoint carries its own reservoir.
func (r *Reader) SeekFrame(frame int64) error {
	if r.index == nil || frame < 0 || frame > math.MaxInt64-r.skip || r.stop > 0 && frame > r.stop-r.skip {
		return ErrRange
	}
	target := frame + r.skip
	span := int64(576 * r.granules)
	// The last synthesized frame is decoder-owned, even after a partial
	// byte read. Re-slice it without rebuilding the two-granule preroll.
	if start := r.position - span; r.bufferedFrame && r.err == nil && target >= start && target <= r.position {
		end := r.position
		if r.stop > 0 && end > r.stop {
			end = r.stop
		}
		lo, hi := (target-start)*int64(r.Channels), (end-start)*int64(r.Channels)
		if r.floats != nil {
			r.pending = r.floats[lo:hi]
		} else {
			r.ready = r.pcm[2*lo : 2*hi]
		}
		return nil
	}
	// Short forward scrubs already have valid overlap and reservoir
	// state. Continuing costs at most the two granules of a cold preroll.
	if r.bufferedFrame && r.err == nil && target > r.position && target-r.position <= 1152 {
		return r.decodeTo(target)
	}
	r.bufferedFrame = false
	s := r.index
	i := sort.Search(s.count, func(i int) bool { return s.at(i).position > target-1152 }) - 1
	offset, position, saved := s.origin, int64(0), 0
	if i >= 0 {
		p := s.at(i)
		offset, position, saved = p.offset, p.position, p.saved
	}
	if _, err := s.source.Seek(offset, io.SeekStart); err != nil {
		return err
	}
	if target-position >= 8*int64(r.Rate) {
		s.buffered = true
		s.source.Enable()
	}
	r.src = s.source
	s.offset, r.position, r.saved = offset, position, saved
	if saved > 0 {
		copy(r.storage[:], s.at(i).reservoir[:saved])
	}
	for c := range r.filters {
		r.filters[c] = filter{}
	}
	r.size = 0
	r.ready = nil
	r.pending = nil
	r.err = nil
	// Main data history is just the last 511 bytes, independent of the
	// Huffman and synthesis stages. Keep two granules of real preroll.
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
	return r.decodeTo(target)
}

func (r *Reader) decodeTo(target int64) error {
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
	if r.floating {
		r.pending = r.pending[len(r.pending)-keep:]
	} else {
		r.ready = r.ready[len(r.ready)-2*keep:]
	}
	return nil
}
