// Adapted from WaxFlow 85d6ebe84bccab9179386fec0943368bcfe60c88; see NOTICE.
package musepack

import "github.com/YHQY-Dev/velora/v2/internal/fault"

// frameState is everything a frame's bitstream fills in and everything the
// next frame reads back: the per-band resolutions and scalefactors, the
// mid/side flags, the quantised samples, and the two pieces of state the
// format carries across frames without ever restating them (the SV8 key-frame
// scalefactor flags and the noise generator). Both stream versions fill the
// same struct so one requantiser serves both.
type frameState struct {
	res  [2][MaxBands]int32
	scfi [2][MaxBands]int32
	scf  [2][MaxBands][3]int32
	ms   [MaxBands]bool
	q    [MaxBands][2][36]int16

	// dscfFlag marks a band whose next scalefactor is coded absolutely: every
	// band at an SV8 key frame, cleared by the first coding after it.
	dscfFlag [2][MaxBands]bool
	// lastMaxBand is the band count the previous SV8 frame coded, which the
	// next non-key frame codes a delta against.
	lastMaxBand int32

	rng prng
}

// init puts the state where the reference's setup leaves it.
func (s *frameState) init() {
	*s = frameState{rng: newPRNG()}
}

// A frame's refusals are shared, so they are fixed: no caller can change
// another's.
var (
	errBook   = fault.Invalid("musepack: frame carries a codeword outside its Huffman book")
	errOver   = fault.Invalid("musepack: frame reads past the end of its packet")
	errResRng = fault.Invalid("musepack: frame codes a quantiser resolution outside -1..17")
)

func (s *frameState) readSV8(r *bitReader, cfg *Config, key bool) error {
	b := sv8Books()

	var maxUsed int32
	if key {
		maxUsed = int32(r.logDec(cfg.MaxBand + 1))
	} else {
		v, ok := b.bands.decode(r)
		if !ok {
			return errBook
		}
		maxUsed = s.lastMaxBand + int32(v)
		if maxUsed > 32 {
			maxUsed -= 33
		}
	}
	s.lastMaxBand = maxUsed

	if maxUsed > 0 {
		for ch := 0; ch < 2; ch++ {
			v, ok := b.res[0].decode(r)
			if !ok {
				return errBook
			}
			s.res[ch][maxUsed-1] = int32(v)
			if s.res[ch][maxUsed-1] > 15 {
				s.res[ch][maxUsed-1] -= 17
			}
		}
		for n := maxUsed - 2; n >= 0; n-- {
			for ch := 0; ch < 2; ch++ {
				t := b.res[0]
				if s.res[ch][n+1] > 2 {
					t = b.res[1]
				}
				v, ok := t.decode(r)
				if !ok {
					return errBook
				}
				s.res[ch][n] = int32(v) + s.res[ch][n+1]
				if s.res[ch][n] > 15 {
					s.res[ch][n] -= 17
				}
			}
		}
		if cfg.MS {
			tot := 0
			for n := int32(0); n < maxUsed; n++ {
				if s.res[0][n] != 0 || s.res[1][n] != 0 {
					tot++
				}
			}
			cnt := r.logDec(tot)
			var flags uint32
			if cnt != 0 && cnt != tot {
				flags = r.enumDec(min(cnt, tot-cnt), tot)
			}
			if cnt*2 > tot {
				flags = ^flags
			}
			for n := maxUsed - 1; n >= 0; n-- {
				if s.res[0][n] != 0 || s.res[1][n] != 0 {
					s.ms[n] = flags&1 != 0
					flags >>= 1
				}
			}
		}
	}
	for n := maxUsed; n <= int32(cfg.MaxBand); n++ {
		s.res[0][n], s.res[1][n] = 0, 0
	}

	if key {
		for n := 0; n < MaxBands; n++ {
			s.dscfFlag[0][n], s.dscfFlag[1][n] = true, true
		}
	}
	for n := int32(0); n < maxUsed; n++ {
		cnt := -1
		if s.res[0][n] != 0 {
			cnt++
		}
		if s.res[1][n] != 0 {
			cnt++
		}
		if cnt < 0 {
			continue
		}
		v, ok := b.scfi[cnt].decode(r)
		if !ok {
			return errBook
		}
		if s.res[0][n] != 0 {
			s.scfi[0][n] = int32(v) >> (2 * cnt)
		}
		if s.res[1][n] != 0 {
			s.scfi[1][n] = int32(v) & 3
		}
	}

	for n := int32(0); n < maxUsed; n++ {
		for ch := 0; ch < 2; ch++ {
			if s.res[ch][n] == 0 {
				continue
			}
			scf := &s.scf[ch][n]
			if s.dscfFlag[ch][n] {
				scf[0] = int32(r.bits(7)) - 6
				s.dscfFlag[ch][n] = false
			} else {
				v, ok := b.dscf[1].decode(r)
				if !ok {
					return errBook
				}
				d := int32(v)
				if d == 64 {
					d += int32(r.bits(6))
				}
				scf[0] = ((scf[2] - 25 + d) & 127) - 6
			}
			for m := 0; m < 2; m++ {
				if (s.scfi[ch][n]<<m)&2 == 0 {
					v, ok := b.dscf[0].decode(r)
					if !ok {
						return errBook
					}
					d := int32(v)
					if d == 31 {
						d = 64 + int32(r.bits(6))
					}
					scf[m+1] = ((scf[m] - 25 + d) & 127) - 6
				} else {
					scf[m+1] = scf[m]
				}
			}
		}
	}

	for n := int32(0); n < maxUsed; n++ {
		for ch := 0; ch < 2; ch++ {
			q := &s.q[n][ch]
			switch res := s.res[ch][n]; {
			case res == 0:
			case res == 2:
				idx := 2 * thres[2]
				for k := 0; k < 36; k += 3 {
					t := b.q[0][0]
					if idx > thres[2] {
						t = b.q[0][1]
					}
					v, ok := t.decode(r)
					if !ok {
						return errBook
					}
					q[k], q[k+1], q[k+2] = int16(idx8_50[v]), int16(idx8_51[v]), int16(idx8_52[v])
					idx = idx>>1 + huffQ2Var[v]
				}
			case res == 1:
				for k := 0; k < 36; k += 18 {
					cnt, ok := b.q1.decode(r)
					if !ok {
						return errBook
					}
					var set uint32
					if cnt > 0 && cnt < 18 {
						set = r.enumDec(min(cnt, 18-cnt), 18)
					}
					if cnt > 9 {
						set = ^set
					}
					for i := k; i < k+18; i++ {
						q[i] = 0
						if set&(1<<17) != 0 {
							q[i] = int16(r.bit()<<1) - 1
						}
						set <<= 1
					}
				}
			case res == -1:
				for k := range q {
					q[k] = s.rng.noise()
				}
			case res <= 4:
				t := b.q[1][res-3]
				for k := 0; k < 36; k += 2 {
					v, ok := t.decode(r)
					if !ok {
						return errBook
					}
					// Two samples in one signed byte, low nibble first.
					q[k] = int16(int8(uint8(v)<<4) >> 4)
					q[k+1] = int16(int8(v) >> 4)
				}
			case res <= 8:
				pair := &b.q[res-3]
				idx := 2 * thres[res]
				for k := range q {
					t := pair[0]
					if idx > thres[res] {
						t = pair[1]
					}
					v, ok := t.decode(r)
					if !ok {
						return errBook
					}
					q[k] = int16(v)
					if v < 0 {
						v = -v
					}
					idx = idx>>1 + uint32(v)
				}
			default:
				extra := int(res) - 9
				off := dc[res+1]
				for k := range q {
					v, ok := b.q9up.decode(r)
					if !ok {
						return errBook
					}
					hi := int32(uint8(v))
					if extra > 0 {
						hi = hi<<extra | int32(r.bits(extra))
					}
					q[k] = int16(hi - int32(off))
				}
			}
		}
	}
	if r.over {
		return errOver
	}
	return nil
}
