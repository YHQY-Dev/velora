package aac

import (
	"encoding/binary"
	"github.com/YHQY-Dev/velora/internal/fault"
	"math"

	"github.com/YHQY-Dev/velora/internal/pcm"
)

var ErrInvalid = fault.Invalid("velora: malformed AAC access unit")
var ErrUnsupported = fault.Feature("velora: unsupported AAC configuration")

type Decoder struct {
	rate, count int
	seed        uint32
	priorSeed   uint32
	last        []byte
	quant       [1024]int // consumed before the next channel is parsed
	ch          [2]channel
	filter      []Filter
}

func New(rate, channels int) (*Decoder, error) {
	if channels < 1 || channels > 2 {
		return nil, ErrUnsupported
	}
	d := &Decoder{rate: rate, count: channels, seed: 0x1f2e3d4c}
	// Channels render serially. Overlap is private, FFT scratch is reusable.
	d.filter = make([]Filter, channels)
	d.filter[0].synthesis = newSynthesis()
	if channels == 2 {
		d.filter[1].synthesis = d.filter[0].synthesis
	}
	return d, nil
}

// Reset restarts the same sample rate and channel layout without allocating
// new transform plans or retaining a decoder per rewind.
func (d *Decoder) Reset() {
	d.seed = 0x1f2e3d4c
	d.last = nil
	for i := range d.filter {
		f := &d.filter[i]
		f.prev = 0
		f.overlap = [1024]float64{}
	}
}

// The trailing half of a window depends on this unit and its PNS seed,
// not the preceding overlap. Replay one validated unit and discard its PCM.
func (d *Decoder) Checkpoint() func() {
	if len(d.last) > 0 && len(d.last) < 8192*d.count {
		data := append([]byte(nil), d.last...)
		prior := d.priorSeed
		return func() { d.Reset(); d.seed = prior; var scratch [4096]byte; _ = d.Decode(data, scratch[:]) }
	}
	seed := d.seed
	var prev [2]int
	var overlap [2][1024]float64
	for i := range d.filter {
		f := &d.filter[i]
		prev[i], overlap[i] = f.prev, f.overlap
	}
	return func() {
		d.seed = seed
		d.last = nil
		for i := range d.filter {
			f := &d.filter[i]
			f.prev, f.overlap = prev[i], overlap[i]
		}
	}
}

func (d *Decoder) Decode(data, dst []byte) error { return d.Render(data, dst, false) }
func (d *Decoder) Render(data, dst []byte, floating bool) error {
	// Borrow the packet only until the next source read.
	d.priorSeed, d.last = d.seed, data
	b := bits{data: data}
	at := 0
	for !b.bad {
		kind := b.read(3)
		switch kind {
		case 7:
			if at != d.count || len(dst) < 2048*at || floating && len(dst) < 4096*at {
				return ErrInvalid
			}
			if at == 2 {
				for j := range d.ch {
					c := &d.ch[j]
					c.predict()
					d.filter[j].Render(&c.spec, c.seq, c.shape, &c.spec)
				}
				if floating {
					pcm.FloatStereo(dst, d.ch[0].spec[:], d.ch[1].spec[:], 1./32768)
				} else {
					pcm.Stereo(dst, d.ch[0].spec[:], d.ch[1].spec[:], 1, true)
				}
				return nil
			}
			for j := 0; j < at; j++ {
				c := &d.ch[j]
				c.predict()
				d.filter[j].Render(&c.spec, c.seq, c.shape, &c.spec)
				for i, x := range c.spec[:] {
					if floating {
						binary.LittleEndian.PutUint32(dst[4*i:], math.Float32bits(float32(x/32768)))
						continue
					}
					x = math.RoundToEven(x)
					if x > 32767 {
						x = 32767
					} else if x < -32768 {
						x = -32768
					}
					binary.LittleEndian.PutUint16(dst[2*(i*at+j):], uint16(int16(x)))
				}
			}
			return nil
		case 6:
			n := b.read(4)
			if n == 15 {
				n += b.read(8) - 1
			}
			b.skip(8 * n)
		case 4:
			b.skip(4)
			align := b.read(1)
			n := b.read(8)
			if n == 255 {
				n += b.read(8)
			}
			if align == 1 {
				b.skip(-b.pos & 7)
			}
			b.skip(8 * n)
		case 0, 1, 3:
			n := 1
			if kind == 1 {
				n = 2
			}
			if at+n > d.count {
				return ErrInvalid
			}
			b.skip(4)
			var common *layout
			var ms mask
			if n == 2 && b.read(1) != 0 {
				var l layout
				l.parse(&b, d.rate)
				if b.bad {
					return ErrInvalid
				}
				common = &l
				mode := b.read(2)
				if mode == 3 {
					return ErrInvalid
				}
				for g := 0; g < l.groups; g++ {
					for k := 0; k < l.max; k++ {
						ms[g][k] = mode == 2 || mode == 1 && b.read(1) == 1
					}
				}
			}
			for j := at; j < at+n; j++ {
				c := &d.ch[j]
				c.parse(&b, d.rate, common, &d.quant)
				if b.bad {
					return ErrInvalid
				}
				c.reconstruct(&d.seed, &d.quant)
			}
			if common != nil {
				stereo(&d.ch[0], &d.ch[1], &ms)
			}
			at += n
		default:
			return ErrUnsupported
		}
	}
	return ErrInvalid
}
