package opus

import "github.com/YHQY-Dev/velora/v2/packets"

// Multi keeps an independent prediction and overlap history per substream.
type Multi struct {
	src          *packets.Opus
	layout       packets.Mapping
	streams      []*Decoder
	width        int
	buf, pending []byte
}

func (d *Multi) PreSkip() uint16 { return d.src.PreSkip }

func NewMulti(src *packets.Opus, m packets.Mapping) *Multi {
	d := &Multi{src: src, layout: m, width: 2}
	for i := 0; i < m.Streams; i++ {
		s := *src
		s.Channels = 1
		if i < m.Coupled {
			s.Channels = 2
		}
		d.streams = append(d.streams, New(&s))
	}
	return d
}
func (d *Multi) EnableFloat() {
	d.width = 4
	for _, s := range d.streams {
		s.EnableFloat()
	}
}
func (d *Multi) Checkpoint() func() {
	if len(d.pending) != 0 {
		return nil
	}
	var resets []func()
	for _, s := range d.streams {
		f := s.Checkpoint()
		if f == nil {
			return nil
		}
		resets = append(resets, f)
	}
	return func() {
		d.pending = nil
		for _, f := range resets {
			f()
		}
	}
}
func (d *Multi) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for len(d.pending) == 0 {
		q, e := d.src.Next()
		if e != nil {
			return 0, e
		}
		if e = d.packet(q, nil); e != nil {
			return 0, e
		}
	}
	n := copy(p, d.pending)
	d.pending = d.pending[n:]
	return n, nil
}
func (d *Multi) SkipPacket(remaining int64) (int, error) {
	if remaining <= 0 {
		return 0, nil
	}
	if len(d.pending) == 0 {
		q, e := d.src.Next()
		if e != nil {
			return 0, e
		}
		if int64(q.Samples) <= remaining {
			var n int
			e = d.packet(q, &n)
			return n, e
		}
		if e = d.packet(q, nil); e != nil {
			return 0, e
		}
	}
	return skipPCM(&d.pending, d.width*d.src.Channels, remaining), nil
}
func (d *Multi) packet(q packets.OpusPacket, discard *int) error {
	rest := q.Data
	w := d.width
	ch := d.src.Channels
	n := 0
	for i, s := range d.streams {
		toc, frames, tail, e := packets.StreamFrames(rest, i == len(d.streams)-1, s.frames[:0])
		if e != nil {
			return e
		}
		rest = tail
		if err := s.decodeFrames(q, int(toc), frames, discard); err != nil {
			return err
		}
		n = len(s.pending) / (w * s.src.Channels)
	}
	if discard != nil {
		return nil
	}
	size := w * n * ch
	if cap(d.buf) < size {
		d.buf = make([]byte, size)
	}
	d.pending = d.buf[:size]
	// Convert Vorbis channel order to the same speaker order as PCM WAVE.
	order := [9][8]int{{}, {0}, {0, 1}, {0, 2, 1}, {0, 1, 2, 3}, {0, 2, 1, 3, 4}, {0, 2, 1, 5, 3, 4}, {0, 2, 1, 6, 5, 3, 4}, {0, 2, 1, 7, 5, 6, 3, 4}}
	for c, j := range order[ch][:ch] {
		x := int(d.layout.Map[j])
		var src []byte
		step, off := 0, 0
		if x == 255 {
			src = []byte{0, 0, 0, 0}
		} else {
			i := x - d.layout.Coupled
			if x < 2*d.layout.Coupled {
				i = x / 2
				off = (x % 2) * w
			}
			s := d.streams[i]
			src = s.pending
			step = w * s.src.Channels
		}
		for k := 0; k < n; k++ {
			copy(d.pending[(k*ch+c)*w:], src[off:off+w])
			off += step
		}
	}
	for _, s := range d.streams {
		s.pending = nil
	}
	return nil
}
