package flac

import (
	"errors"
	"io"
	"sort"
)

var ErrFrameRange = errors.New("velora: sample frame out of range")

func (r *Reader) TotalFrames() int64 {
	if r.total == 0 {
		return -1
	}
	return int64(r.total)
}

type checkpoint struct {
	offset        int64
	frame, sample uint64
}

type seekIndex struct {
	source io.ReadSeeker
	offset int64
	points []checkpoint
	stride uint64
	limit  int
}

func (r *Reader) EnableSeek(src io.ReadSeeker, base int64) {
	r.index = &seekIndex{source: src, offset: base, stride: 32, limit: 4096, points: []checkpoint{{offset: base}}}
}

func (r *Reader) ConfigureIndex(limit, scale int) {
	r.index.limit = limit
	r.index.stride = 8 * uint64(scale)
}

// Record only validated boundaries. Buffered read-ahead must not affect offsets.
func (s *seekIndex) record(frame, sample uint64, size int64) {
	if s.limit > 1 && frame%s.stride == 0 && frame > s.points[len(s.points)-1].frame {
		if len(s.points) == s.limit {
			for i := 1; i < s.limit/2; i++ {
				s.points[i] = s.points[2*i]
			}
			s.points = s.points[:s.limit/2]
			s.stride *= 2
		}
		s.points = append(s.points, checkpoint{offset: s.offset, frame: frame, sample: sample})
	}
	s.offset += size
}

func (r *Reader) SeekFrame(frame int64) error {
	target := uint64(frame)
	if frame < 0 || r.total != 0 && target > r.total {
		return ErrFrameRange
	}
	s := r.index
	i := sort.Search(len(s.points), func(i int) bool { return s.points[i].sample > target }) - 1
	at := s.points[i]
	if target-at.sample > uint64(8*r.maxBlock) && r.minBlock == r.maxBlock {
		at = r.locate(at, target)
	}
	if _, err := s.source.Seek(at.offset, io.SeekStart); err != nil {
		return err
	}
	r.src.Reset(s.source)
	s.offset = at.offset
	r.frames, r.decoded = at.frame, at.sample
	r.pending = nil
	r.terminal = nil
	r.short = false
	for r.decoded < target {
		if err := r.next(); err != nil {
			r.terminal = err
			if err == io.EOF {
				return ErrFrameRange
			}
			return err
		}
	}
	// Reuse the validated frame when the target is inside it, including
	// odd byte offsets left by the previous caller's Read.
	keep := int(r.decoded-target) * r.Channels * r.Bytes()
	r.pending = r.pending[len(r.pending)-keep:]
	return nil
}
