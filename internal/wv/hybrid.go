package wv

import (
	"math"
	"math/bits"
)

// The hybrid base stream transmits an interval rather than the exact
// residual. Its midpoint feeds the normal decorrelation and CRC path.
type hybrid struct {
	channels                  int
	bitrate, balance          bool
	level, rate, delta, limit [2]uint32
}

func (h *hybrid) init(p []byte, flags uint32, ch int) error {
	h.channels = ch
	h.bitrate = flags&0x200 != 0
	h.balance = flags&0x400 != 0
	word := func() uint16 { x := le.Uint16(p); p = p[2:]; return x }
	if h.bitrate {
		if len(p) < 2*ch {
			return invalid
		}
		for i := 0; i < ch; i++ {
			h.level[i] = uint32(expand(word()))
		}
	}
	if len(p) != 2*ch && len(p) != 4*ch {
		return invalid
	}
	for i := 0; i < ch; i++ {
		h.rate[i] = uint32(word()) << 16
	}
	if len(p) > 0 {
		for i := 0; i < ch; i++ {
			h.delta[i] = uint32(expand(word()))
		}
	}
	return nil
}

var logarithms [256]uint32

func init() {
	for i := range logarithms {
		logarithms[i] = uint32(math.Round(256 * math.Log2(1+float64(i)/256)))
	}
}
func (h *hybrid) observe(ch int, v uint32) {
	h.level[ch] -= (h.level[ch] + 128) >> 8
	v += v >> 9
	n := bits.Len32(v)
	h.level[ch] += uint32(n<<8) + logarithms[byte(uint64(v)<<9>>n)]
}
func (h *hybrid) update() {
	var rate, level [2]int
	for i := 0; i < h.channels; i++ {
		h.rate[i] += h.delta[i]
		rate[i] = int(h.rate[i] >> 16)
		level[i] = int((h.level[i] + 128) >> 8)
	}
	if h.bitrate && h.balance && h.channels == 2 {
		bias := (level[1] - level[0] + rate[1] + 1) >> 1
		if bias > rate[0] {
			bias = rate[0]
		} else if bias < -rate[0] {
			bias = -rate[0]
		}
		rate[1] = rate[0] + bias
		rate[0] -= bias
	}
	for i := 0; i < h.channels; i++ {
		n := rate[i]
		if h.bitrate {
			n = level[i] - n + 256
		}
		h.limit[i] = 0
		if n > 0 {
			h.limit[i] = uint32(expand(uint16(n)))
		}
	}
}
func (e *entropy) midpoint(ch int, base, size uint32) uint32 {
	h := &e.hybrid
	if ch == 0 {
		h.update()
	}
	limit := h.limit[ch]
	if limit == 0 {
		return base + e.bounded(size)
	}
	for size-1 > limit {
		half := size / 2
		if e.read(1) == 0 {
			size = half
		} else {
			size -= half
			base += half
		}
	}
	if e.fix != nil {
		e.fix.diff[ch] = int32(e.fix.bounded(size)) - int32(size/2)
	}
	return base + size/2
}
