package decode

import (
	"io"
	"math"

	"github.com/YHQY-Dev/velora/v2/internal/broadcast/dolby"
	"github.com/YHQY-Dev/velora/v2/internal/broadcast/wma"
)

// pos is the byte position after the replay unit, not its starting position.
// offset is relative to the sync stream or ASF Data Object respectively.
type broadcastPoint struct {
	pos, offset   int64
	noise         uint64
	dither        *dolby.Noise
	history       *wma.Checkpoint
	object, block int
}

type broadcastIndex struct {
	points []broadcastPoint
	limit  int
	stride int64
}

func (b *broadcastStream) configure(o options, historyBytes int) {
	cost, maxPoints := 56, 512
	if b.s.Codec != CodecWMA {
		cost += 288
	} else if historyBytes != 0 {
		cost += historyBytes
		maxPoints = 16
	}
	if o.policy == SeekDisabled || o.budget > 0 && o.budget < 2*cost {
		return
	}
	limit, scale := o.limits(maxPoints, cost)
	b.index.limit = limit
	b.index.stride = int64(b.s.SampleRate) * int64(scale) / 8
}

func (b *broadcastStream) remember(p broadcastPoint, nstate *dolby.Noise, history *wma.Decoder) {
	s := &b.index
	p.pos = b.pos + int64(len(b.buf))
	if s.limit == 0 || p.pos == 0 {
		return
	}
	gap := s.stride * int64(b.Format().BitsPerSample/8*b.s.Channels)
	n := len(s.points)
	if n != 0 && p.pos-s.points[n-1].pos < gap {
		return
	}
	if n == s.limit {
		for i := 0; i < n/2; i++ {
			s.points[i] = s.points[2*i+1]
		}
		for i := n / 2; i < n; i++ {
			s.points[i] = broadcastPoint{}
		}
		s.points = s.points[:n/2]
		s.stride *= 2
	} else if n == cap(s.points) {
		size := 2*n + 8
		if size > s.limit {
			size = s.limit
		}
		v := make([]broadcastPoint, n, size)
		copy(v, s.points)
		s.points = v
	}
	if nstate != nil {
		p.dither = new(dolby.Noise)
		*p.dither = *nstate
	}
	if history != nil {
		p.history = history.Snapshot()
	}
	s.points = append(s.points, p)
}

func (b *broadcastStream) seek(frame int64) error {
	width := int64(b.s.Channels * b.Format().BitsPerSample / 8)
	if frame < 0 || frame > math.MaxInt64/width {
		return ErrFrameRange
	}
	target := frame * width
	start := b.pos - int64(b.off)
	if target >= start && target <= start+int64(len(b.buf)) && b.err == nil {
		b.off = int(target - start)
		b.pos = target
		return nil
	}
	var best broadcastPoint
	for i := len(b.index.points) - 1; i >= 0; i-- {
		if p := b.index.points[i]; p.pos <= target {
			best = p
			break
		}
	}
	if target < b.pos || best.pos > b.pos+int64(len(b.buf)-b.off) || b.err != nil {
		if err := b.restart(best); err != nil {
			b.err = err
			return err
		}
		b.pos = best.pos
		b.buf = b.buf[:0]
		b.off = 0
		b.err = nil
	}
	for b.pos < target {
		if b.off < len(b.buf) {
			n := int64(len(b.buf) - b.off)
			if n > target-b.pos {
				n = target - b.pos
			}
			b.pos += n
			b.off += int(n)
			continue
		}
		if b.err == io.EOF {
			return ErrFrameRange
		}
		if b.err != nil {
			return b.err
		}
		b.buf = b.buf[:0]
		b.off = 0
		b.discardUntil = target
		b.err = b.next(b.output)
		b.discardUntil = 0
	}
	return nil
}
