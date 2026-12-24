// Package he extends a mono or stereo AAC-LC core with SBR and PS.
package he

import "github.com/YHQY-Dev/velora/v2/internal/pcm"

func min(x, y int) int {
	if x < y {
		return x
	}
	return y
}
func max(x, y int) int {
	if x > y {
		return x
	}
	return y
}

type reader struct {
	data     []byte
	pos, end int
}

func (r *reader) Position() int { return r.pos }
func (r *reader) ReadBits(n int) (int, error) {
	if n < 0 || n > 32 || n > r.end-r.pos {
		return 0, errSBR
	}
	v := 0
	for ; n > 0; n-- {
		v = v*2 + int(r.data[r.pos/8]>>(7-r.pos%8)&1)
		r.pos++
	}
	return v, nil
}

type Decoder struct {
	element *sbrElement
	hit     bool
	out     [2][2048]float64
}

func New(rate int, stereo bool) *Decoder { return &Decoder{element: newSBRElement(2*rate, stereo)} }
func (d *Decoder) Parse(data []byte, pos, n int, crc bool) error {
	if n < 0 || pos < 0 || pos+n > len(data)*8 || d.hit {
		return errSBR
	}
	r := reader{data, pos, pos + n}
	if err := d.element.parseExtension(&r, crc, n); err != nil {
		return err
	}
	d.hit = true
	return nil
}

// Clone snapshots predictive state between access units. Frequency tables
// are replaced rather than mutated on a new header; only smoothing history
// and the optional PS decoder need independent backing storage.
func (d *Decoder) Clone() *Decoder {
	if d == nil {
		return nil
	}
	e := *d.element
	for i := range e.ch {
		c := &e.ch[i]
		c.gTemp = append([][64]float64(nil), c.gTemp...)
		c.qTemp = append([][64]float64(nil), c.qTemp...)
	}
	if e.ps != nil {
		p := *e.ps
		e.ps = &p
	}
	return &Decoder{element: &e}
}

func (d *Decoder) Render(left, right []float64, dst []byte, floating, downsampled bool) error {
	n := 2048
	if downsampled {
		n = 1024
	}
	discard := dst == nil
	if !discard && (len(dst) < 4*n || floating && len(dst) < 8*n) {
		return errSBR
	}
	e := d.element
	var scratch [sbrSlots][64]complex128
	x := e.process(0, left, d.hit, &scratch)
	l, r := d.out[0][:n], d.out[1][:n]
	switch {
	case e.stereo:
		e.ch[0].synthesize(x, l, discard)
		e.ch[1].synthesize(e.process(1, right, d.hit, &scratch), r, discard)
	case e.ps != nil:
		a, b := e.ps.apply(x, e.ch[0].ahead(), d.hit && e.psHit)
		e.ch[0].synthesize(a, l, discard)
		e.ch[1].synthesize(b, r, discard)
	default:
		e.ch[0].synthesize(x, l, discard)
		r = l
	}
	d.hit = false
	if discard {
		return nil
	}
	if floating {
		pcm.FloatStereo(dst, l, r, 1./32768)
	} else {
		pcm.Stereo(dst, l, r, 1, true)
	}
	return nil
}
