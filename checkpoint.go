package velora

import (
	"io"
	"sort"
)

// The index is populated only while decoding seekable streams. Keep at most
// 64 states, thinning uniformly rather than keeping only recent positions.
// Positions count delivered PCM bytes, including any partial sample reads.
type checkpoint struct {
	position, offset int64
	restore          func()
}
type seekIndex struct {
	points []checkpoint
	stride int64
	limit  int // even; zero uses the default
}

func (s *seekIndex) due(position int64, format PCMFormat) bool {
	if s.limit == 1 {
		return false
	}
	if s.stride == 0 {
		s.stride = int64(format.SampleRate) * int64(format.Channels) * int64(format.BitsPerSample/8)
	}
	last := int64(0)
	if n := len(s.points); n > 0 {
		last = s.points[n-1].position
	}
	return position-last >= s.stride
}
func (s *seekIndex) add(position int64, source io.Seeker, restore func()) {
	if restore == nil {
		return
	}
	var offset int64
	if source != nil {
		var err error
		offset, err = source.Seek(0, io.SeekCurrent)
		if err != nil || offset < 0 {
			return
		}
	}
	limit := s.limit
	if limit == 0 {
		limit = 64
	}
	if len(s.points) == limit {
		half := limit / 2
		// An Ogg header cursor at zero lets us reuse the setup on replay.
		offsetIndex := 1
		if s.points[0].position == 0 {
			offsetIndex = 0
		}
		for i := 0; i < half; i++ {
			s.points[i] = s.points[2*i+offsetIndex]
		}
		for i := half; i < limit; i++ {
			s.points[i] = checkpoint{}
		}
		s.points = s.points[:half]
		s.stride *= 2
	}
	s.points = append(s.points, checkpoint{position, offset, restore})
}
func (s *seekIndex) before(target int64) *checkpoint {
	i := sort.Search(len(s.points), func(i int) bool { return s.points[i].position > target })
	if i == 0 {
		return nil
	}
	return &s.points[i-1]
}
func (p *checkpoint) resume(source io.Seeker) error {
	if source != nil {
		if _, err := source.Seek(p.offset, io.SeekStart); err != nil {
			return err
		}
	}
	p.restore()
	return nil
}
