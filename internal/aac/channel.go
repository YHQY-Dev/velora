package aac

import "math"

type layout struct {
	seq                Sequence
	shape, max, groups int
	lengths            [8]int
	bands              []int
	limit              int
}

func (l *layout) parse(b *bits, rate int) {
	if b.read(1) != 0 {
		b.bad = true
		return
	}
	l.seq = Sequence(b.read(2))
	l.shape = b.read(1)
	l.groups = 1
	l.lengths[0] = 1
	if l.seq == EightShort {
		l.max = b.read(4)
		for j := 0; j < 7; j++ {
			if b.read(1) == 0 {
				l.groups++
				l.lengths[l.groups-1] = 0
			}
			l.lengths[l.groups-1]++
		}
	} else {
		l.max = b.read(6)
		if b.read(1) != 0 {
			b.bad = true
			return
		}
	}
	var a, s []int
	var t, u int
	switch rate {
	case 96000, 88200:
		a, s, t, u = b140, b141, 31, 9
	case 64000:
		a, s, t, u = b138, b139, 34, 10
	case 48000, 44100:
		a, s, t, u = b129, b130, 42, 14
		if rate == 48000 {
			t = 40
		}
	case 32000:
		a, s, t, u = b131, b130, 51, 14
	case 24000, 22050:
		a, s, t, u = b136, b137, 46, 14
	case 16000, 12000, 11025:
		a, s, t, u = b134, b135, 42, 14
	default:
		a, s, t, u = b132, b133, 39, 14
	}
	l.bands, l.limit = a, t
	if l.seq == EightShort {
		l.bands, l.limit = s, u
	}
	if l.max >= len(l.bands) {
		b.bad = true
		l.max = 0
	}
	if l.max < l.limit {
		l.limit = l.max
	}
}

type band struct {
	book int
	gain float64
}
type channel struct {
	layout
	filter Filter
	// One long group (6-bit count) or up to eight short groups (4-bit counts).
	info    [8 * 15]band
	filters [8][3]prediction
	spec    [1024]float64
}

func (c *channel) sections(b *bits, gain int) {
	width := 5
	if c.seq == EightShort {
		width = 3
	}
	escape := 1<<width - 1
	for g := 0; g < c.groups; g++ {
		for k := 0; k < c.max && !b.bad; {
			id := b.read(4)
			n := 0
			for {
				v := b.read(width)
				n += v
				if v != escape || n > c.max {
					break
				}
			}
			if id == 12 || n == 0 || k+n > c.max {
				b.bad = true
				return
			}
			for j := 0; j < n; j++ {
				c.info[g*15+k] = band{book: id}
				k++
			}
		}
	}
	noise, intensity, first := gain-90, 0, true
	for g := 0; g < c.groups; g++ {
		for k := 0; k < c.max; k++ {
			p := &c.info[g*15+k]
			exp := 0
			switch p.book {
			case 0:
				continue
			case 13:
				if first {
					noise += b.read(9) - 256
					first = false
				} else {
					noise += b.symbol(0) - 60
				}
				exp = noise
			case 14, 15:
				intensity += b.symbol(0) - 60
				exp = -intensity
			default:
				gain += b.symbol(0) - 60
				if gain < 0 || gain > 255 {
					b.bad = true
					return
				}
				exp = gain - 100
			}
			if exp > 256 || exp < -256 {
				b.bad = true
				return
			}
			p.gain = bandGain[exp+256]
		}
	}
}

const powerLimit = 8192

var powers [2 * powerLimit]float64
var bandGain [513]float64

func init() {
	for i := range bandGain {
		bandGain[i] = math.Exp2(float64(i-256) / 4)
	}
	for i := 1; i < powerLimit; i++ {
		v := math.Pow(float64(i), 4./3)
		powers[powerLimit+i], powers[powerLimit-i] = v, -v
	}
}
func (c *channel) parse(b *bits, rate int, common *layout, quant *[1024]int16) {
	gain := b.read(8)
	if common != nil {
		c.layout = *common
	} else {
		c.layout.parse(b, rate)
	}
	if b.bad {
		return
	}
	c.sections(b, gain)
	if b.bad {
		return
	}
	var loc, amp [4]int
	n := 0
	if b.read(1) != 0 {
		n = b.read(2) + 1
		start := b.read(6)
		if c.seq == EightShort || start >= len(c.bands)-1 {
			b.bad = true
			return
		}
		pos := c.bands[start]
		for j := 0; j < n; j++ {
			pos += b.read(5)
			if pos >= 1024 {
				b.bad = true
				return
			}
			loc[j] = pos
			amp[j] = b.read(4)
		}
	}
	c.filters = [8][3]prediction{}
	if b.read(1) != 0 {
		c.tns(b)
	}
	if b.read(1) != 0 {
		b.bad = true
	}
	if b.bad {
		return
	}
	// Every coded band overwrites its vectors. Only pulse positions may
	// refer to an uncoded coefficient before reconstruction.
	for j := 0; j < n; j++ {
		quant[loc[j]] = 0
	}
	offset := 0
	for g := 0; g < c.groups; g++ {
		for k := 0; k < c.max; k++ {
			id := c.info[g*15+k].book
			if id == 0 || id >= 13 {
				continue
			}
			for w := 0; w < c.lengths[g]; w++ {
				base := offset + w*128
				b.vectors(id, quant[base+c.bands[k]:base+c.bands[k+1]])
				if b.bad {
					return
				}
			}
		}
		offset += 128 * c.lengths[g]
	}
	for j := 0; j < n; j++ {
		v := &quant[loc[j]]
		if *v > 0 {
			*v += int16(amp[j])
		} else {
			*v -= int16(amp[j])
		}
		if *v <= -powerLimit || *v >= powerLimit {
			b.bad = true
			return
		}
	}
}

// A PNS band consumes one LCG step per coefficient. Compose affine
// transforms modulo 2^32 instead of generating and normalizing noise.
func (c *channel) advanceNoise(seed *uint32) {
	n := 0
	for g := 0; g < c.groups; g++ {
		for k := 0; k < c.max; k++ {
			if c.info[g*15+k].book == 13 {
				n += c.lengths[g] * (c.bands[k+1] - c.bands[k])
			}
		}
	}
	a, b := uint32(1664525), uint32(1013904223)
	for ; n != 0; n >>= 1 {
		if n&1 != 0 {
			*seed = a*(*seed) + b
		}
		a, b = a*a, (a+1)*b
	}
}

func (c *channel) reconstruct(seed *uint32, quant *[1024]int16) {
	c.spec = [1024]float64{}
	offset := 0
	for g := 0; g < c.groups; g++ {
		for k := 0; k < c.max; k++ {
			p := c.info[g*15+k]
			for w := 0; w < c.lengths[g]; w++ {
				base := offset + w*128
				lo, hi := base+c.bands[k], base+c.bands[k+1]
				switch p.book {
				case 0, 14, 15:
					continue
				case 13:
					sum := 0.
					for i := lo; i < hi; i++ {
						*seed = *seed*1664525 + 1013904223
						x := float64(int32(*seed))
						sum += x * x
						c.spec[i] = x
					}
					scale := p.gain / math.Sqrt(sum)
					for i := lo; i < hi; i++ {
						c.spec[i] *= scale
					}
				default:
					out := c.spec[lo:hi]
					for i, v := range quant[lo:hi] {
						out[i] = powers[powerLimit+int(v)] * p.gain
					}
				}
			}
		}
		offset += 128 * c.lengths[g]
	}
}
