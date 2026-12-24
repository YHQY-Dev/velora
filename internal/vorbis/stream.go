package vorbis

import (
	"encoding/binary"
	"io"
	"math"
	"math/bits"
	"sync"

	"github.com/YHQY-Dev/velora/v2/internal/mdct"
	"github.com/YHQY-Dev/velora/v2/internal/ogg"
	"github.com/YHQY-Dev/velora/v2/internal/pcm"
	"github.com/YHQY-Dev/velora/v2/internal/webm"
)

// Identification restricts block sizes to powers of two from 64 to 8192.
var windows [13]struct {
	once   sync.Once
	values []float64
}

func sharedWindow(n int) []float64 {
	w := &windows[bits.TrailingZeros(uint(n))]
	w.once.Do(func() {
		w.values = make([]float64, n)
		for j := range w.values {
			s := math.Sin(math.Pi * .5 * (float64(j) + .5) / float64(n))
			w.values[j] = math.Sin(math.Pi * .5 * s * s)
		}
	})
	return w.values
}

type Decoder struct {
	Rate, Channels int
	src            ogg.Source
	configuration
	half                      [2]int
	plans                     [2]*mdct.Plan
	win                       [2][]float64
	spectrum, curve, previous [][]float64
	scratch                   []byte
	prev                      int
	samples                   int64
	pcm, ready                []byte
	floating                  bool
	last                      []byte
}

// Validate comment lengths without retaining untrusted metadata.
func validComments(p []byte) bool {
	if len(p) < 8 {
		return false
	}
	vendor := binary.LittleEndian.Uint32(p)
	if vendor > uint32(len(p)-8) {
		return false
	}
	p = p[4+int(vendor):]
	count := binary.LittleEndian.Uint32(p)
	p = p[4:]
	for ; count > 0; count-- {
		if len(p) < 4 {
			return false
		}
		n := binary.LittleEndian.Uint32(p)
		if n > uint32(len(p)-4) {
			return false
		}
		p = p[4+int(n):]
	}
	return len(p) > 0 && p[0]&1 != 0
}

// Identify validates the identification packet without reading comments or codebooks.
func Identify(id []byte) (rate, channels int, err error) {
	if len(id) != 30 || string(id[:7]) != "\x01vorbis" || binary.LittleEndian.Uint32(id[7:]) != 0 || id[29]&1 == 0 {
		return 0, 0, ErrInvalid
	}
	rate, channels = int(binary.LittleEndian.Uint32(id[12:])), int(id[11])
	small, big := id[28]&15, id[28]>>4
	if small < 6 || big > 13 || small > big || channels == 0 || rate <= 0 {
		return 0, 0, ErrInvalid
	}
	if channels > 8 {
		return 0, 0, ErrUnsupported
	}
	return rate, channels, nil
}
func Open(src ogg.Source, id []byte) (*Decoder, error) {
	rate, channels, e := Identify(id)
	if e != nil {
		return nil, e
	}
	d := &Decoder{src: src, Channels: channels, Rate: rate}
	small, big := id[28]&15, id[28]>>4
	for _, kind := range []byte{3, 5} {
		p, err := src.Next()
		if err != nil {
			return nil, err
		}
		if len(p.Data) < 7 || p.Data[0] != kind || string(p.Data[1:7]) != "vorbis" {
			return nil, ErrInvalid
		}
		if kind == 3 && !validComments(p.Data[7:]) {
			return nil, ErrInvalid
		}
		if kind == 5 {
			if err := d.configure(p.Data[7:]); err != nil {
				return nil, err
			}
		}
	}
	d.half = [2]int{1 << (small - 1), 1 << (big - 1)}
	d.plans = mdct.Pair(d.half[0], d.half[1])
	for i, n := range d.half {
		d.win[i] = sharedWindow(n)
	}
	n := d.half[1]
	planes := make([][]float64, 3*d.Channels)
	samples := make([]float64, n*len(planes))
	d.spectrum, d.curve, d.previous = planes[:d.Channels], planes[d.Channels:2*d.Channels], planes[2*d.Channels:]
	// The inverse consumes all bins before writing any output. Place each
	// floor next to its spectrum so the pair can hold both output halves.
	for i := range d.spectrum {
		d.curve[i] = samples[: n : 2*n]
		d.spectrum[i] = samples[n : 2*n : 2*n]
		d.previous[i] = samples[2*n : 3*n : 3*n]
		samples = samples[3*n:]
	}
	d.scratch = make([]byte, n*d.Channels)
	return d, nil
}
func (d *Decoder) EnableFloat() { d.floating = true; d.pcm = nil }
func (d *Decoder) Read(dst []byte) (int, error) {
	if len(dst) == 0 {
		return 0, nil
	}
	for len(d.ready) == 0 {
		p, err := d.src.Next()
		if err != nil {
			return 0, err
		}
		if err := d.decode(p); err != nil {
			return 0, err
		}
	}
	n := copy(dst, d.ready)
	d.ready = d.ready[n:]
	return n, nil
}

// Checkpoint stores only the overlap needed to reconstruct the next packet.
func (d *Decoder) Checkpoint() func() {
	if len(d.ready) != 0 {
		return nil
	}
	reset := d.src.PageCheckpoint()
	if reset == nil {
		return nil
	}
	n, samples := d.prev, d.samples
	// Rebuild the trailing overlap with no left neighbor. Only the current
	// packet affects the right window. Fall back for unusually large packets.
	if len(d.last) > 0 && len(d.last) < 8*n*d.Channels {
		data := append([]byte(nil), d.last...)
		return func() { reset(); d.prev = 0; d.samples = samples; _ = d.decode(ogg.Packet{Data: data}); d.ready = nil }
	}
	history := make([]float64, n*d.Channels)
	for i, ch := range d.previous {
		copy(history[i*n:], ch[:n])
	}
	return func() {
		reset()
		d.ready = nil
		d.prev, d.samples = n, samples
		d.last = nil
		for i, ch := range d.previous {
			copy(ch, history[i*n:(i+1)*n])
		}
	}
}

// Skip advances over complete packets using their mode bits. Leave one
// full long window for the caller to rebuild the exact right overlap.
func (d *Decoder) Skip(frames int64, due func(int64) bool, record func(int64)) (int64, error) {
	if len(d.ready) > 0 {
		return 0, nil
	}
	start := d.samples
	for frames-(d.samples-start) >= int64(2*d.half[1]) {
		p, e := d.src.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return d.samples - start, e
		}
		b := cursor{data: p.Data}
		if b.flag() {
			return d.samples - start, ErrInvalid
		}
		idx := b.read(ilog(len(d.modes) - 1))
		if idx >= len(d.modes) || len(p.Data) == 0 {
			return d.samples - start, ErrInvalid
		}
		n := d.half[0]
		if d.modes[idx].large {
			n = d.half[1]
		}
		count := int64(0)
		if d.prev != 0 {
			count = int64((n + d.prev) / 2)
		}
		if p.EOS && p.Granule >= 0 {
			if p.Granule < d.samples {
				return d.samples - start, ErrInvalid
			}
			if count > p.Granule-d.samples {
				count = p.Granule - d.samples
			}
		}
		count -= d.padding()
		if count < 0 {
			return d.samples - start, ErrInvalid
		}
		// Only page ends chosen for the index need a real right window.
		// The left overlap was skipped, so never expose this packet's PCM.
		if due(d.samples-start+count) && d.src.PageCheckpoint() != nil {
			if err := d.decode(p); err != nil {
				return d.samples - start, err
			}
			d.ready = nil
			record(d.samples - start)
			continue
		}
		d.samples += count
		d.prev = n
		d.last = nil
	}
	return d.samples - start, nil
}
func (d *Decoder) padding() int64 {
	if w, ok := d.src.(*webm.Reader); ok {
		return (w.Padding*int64(d.Rate) + 500000000) / 1000000000
	}
	return 0
}
func (d *Decoder) decode(p ogg.Packet) error {
	b := &cursor{data: p.Data}
	if b.flag() {
		return ErrInvalid
	}
	index := b.read(ilog(len(d.modes) - 1))
	if index >= len(d.modes) {
		return ErrInvalid
	}
	mode := d.modes[index]
	m := &d.maps[mode.mapping]
	size, left, right := 0, 0, 0
	if mode.large {
		size = 1
		left = b.read(1)
		right = b.read(1)
	}
	n := d.half[size]
	var used, live [8]bool
	for c := range d.spectrum {
		d.spectrum[c] = d.spectrum[c][:n]
		for i := range d.spectrum[c] {
			d.spectrum[c][i] = 0
		}
		f := &d.floors[m.sub[m.mux[c]][0]]
		used[c] = f.curve(b, d.books, d.curve[c][:n])
		live[c] = used[c]
	}
	if b.bad {
		return ErrInvalid
	}
	for _, pair := range m.pairs {
		a, c := pair[0], pair[1]
		if live[a] || live[c] {
			live[a], live[c] = true, true
		}
	}
	for i, sub := range m.sub {
		var planes [8][]float64
		var flags [8]bool
		count := 0
		for c, k := range m.mux {
			if k == i {
				planes[count], flags[count] = d.spectrum[c], live[c]
				count++
			}
		}
		d.residues[sub[1]].decode(b, d.books, planes[:count], flags[:count], d.scratch)
		if b.bad {
			break
		}
	}
	// A residue may terminate at the packet boundary (Vorbis I §4.3.5).
	for i := len(m.pairs) - 1; i >= 0; i-- {
		pair := m.pairs[i]
		uncouple(d.spectrum[pair[0]], d.spectrum[pair[1]])
	}
	// Output precision is selected after Open. Delay allocation until
	// the first overlap, avoiding a discarded integer buffer for floats.
	if d.pcm == nil && d.prev != 0 {
		size := 2 * d.half[1] * d.Channels
		if d.floating {
			size *= 2
		}
		d.pcm = make([]byte, size)
	}
	frames := (n + d.prev) / 2
	if d.prev == 0 {
		frames = 0
	}
	if p.EOS && p.Granule >= 0 {
		left := p.Granule - d.samples
		if left < 0 {
			return ErrInvalid
		}
		if left < int64(frames) {
			frames = int(left)
		}
	}
	frames -= int(d.padding())
	if frames < 0 {
		return ErrInvalid
	}
	for c, x := range d.spectrum {
		w := d.curve[c][:2*n]
		if used[c] {
			for i := range x {
				x[i] *= d.curve[c][i]
			}
			d.plans[size].Inverse(x, w)
		} else {
			for i := range w {
				w[i] = 0
			}
		}
		lw, rw := d.win[left], d.win[right]
		if d.Channels == 2 && n == d.prev && len(lw) == n && len(rw) == n {
			mdct.Overlap(w, d.previous[c], lw, rw, d.curve[c][:n], 1)
			continue
		}
		start := (n - len(lw)) / 2
		end := (n - len(rw)) / 2
		for i := 0; i < start; i++ {
			w[i] = 0
		}
		for i, v := range lw {
			w[start+i] *= v
		}
		for i, v := range rw {
			w[2*n-end-1-i] *= v
		}
		for i := 2*n - end; i < 2*n; i++ {
			w[i] = 0
		}
		if d.Channels == 2 && n == d.prev {
			// Floor scratch is no longer live after the inverse transform.
			prev, plane := d.previous[c][:n], d.curve[c][:n]
			for i := range plane {
				plane[i] = prev[i] + w[i]
			}
			copy(prev, w[n:])
			continue
		}
		for i := 0; i < frames; i++ {
			v := 0.
			if i < d.prev {
				v = d.previous[c][i]
			}
			if j := i + (n-d.prev)/2; j >= 0 {
				v += w[j]
			}
			if d.floating {
				binary.LittleEndian.PutUint32(d.pcm[4*(i*d.Channels+c):], math.Float32bits(float32(v)))
				continue
			}
			v = math.Round(v * 32768)
			if v < -32768 {
				v = -32768
			} else if v > 32767 {
				v = 32767
			}
			binary.LittleEndian.PutUint16(d.pcm[2*(i*d.Channels+c):], uint16(int16(v)))
		}
		copy(d.previous[c], w[n:])
	}
	if d.Channels == 2 && n == d.prev {
		if d.floating {
			pcm.FloatStereo(d.pcm, d.curve[0][:frames], d.curve[1][:frames], 1)
		} else {
			pcm.Stereo(d.pcm, d.curve[0][:frames], d.curve[1][:frames], 32768, false)
		}
	}
	d.prev = n
	d.last = p.Data // borrowed until the next packet read
	d.samples += int64(frames)
	width := 2
	if d.floating {
		width = 4
	}
	d.ready = d.pcm[:frames*d.Channels*width]
	return nil
}
