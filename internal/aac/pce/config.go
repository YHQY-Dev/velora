// Package pce recognizes AAC-LC program layouts equivalent to the standard
// channel configurations. It does not infer a layout from the channel count.
package pce

var Rates = [13]int{96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050, 16000, 12000, 11025, 8000, 7350}

// BackFirst denotes eight channels with the back pair before the side pair.
const BackFirst = 8

// PairFirst marks PCE streams whose raw elements are already in output
// order. This flag is internal and is never an MPEG channel configuration.
const PairFirst = 16

// Parse returns the equivalent channel configuration, frequency index and
// byte offset after the comment. A zero configuration is unsupported.
func Parse(data []byte, start int) (int, int, int) {
	pos := start
	take := func(n int) int {
		v := 0
		for ; n > 0; n-- {
			if pos >= len(data)*8 {
				return -1
			}
			v = v*2 + int(data[pos/8]>>(7-pos%8)&1)
			pos++
		}
		return v
	}
	take(4)
	if take(2) != 1 {
		return 0, 0, 0
	}
	freq := take(4)
	front, side, back, lfe := take(4), take(4), take(4), take(2)
	if take(3) != 0 || take(4) != 0 || take(3) != 0 || front < 1 || front > 2 || side > 1 || back > 2 || lfe > 1 {
		return 0, 0, 0
	}
	var pair, single int
	var groups [3]string
	for i, n := range []int{front, side, back} {
		for j := 0; j < n; j++ {
			v := take(5)
			if v < 0 {
				return 0, 0, 0
			}
			if v >= 16 {
				tag := pair
				// FFmpeg's 7.1 PCE declares back pair 2 then side pair 1
				// in the back group, with the back pair coded first.
				if i == 2 && back == 2 && groups[0] == "SP" {
					tag = 2 - j
				}
				if v-16 != tag {
					return 0, 0, 0
				}
				pair++
				groups[i] += "P"
			} else {
				if v != single {
					return 0, 0, 0
				}
				single++
				groups[i] += "S"
			}
		}
	}
	if lfe == 1 && take(4) != 0 {
		return 0, 0, 0
	}
	pos = (pos + 7) &^ 7
	length := take(8)
	end := pos/8 + length
	if length < 0 || end > len(data) {
		return 0, 0, 0
	}
	var cfg int
	switch groups {
	case [3]string{"S", "", ""}:
		cfg = 1
	case [3]string{"P", "", ""}:
		cfg = 2
	case [3]string{"PS", "", ""}, [3]string{"PS", "", "S"}, [3]string{"PS", "", "P"}, [3]string{"PS", "S", "P"}, [3]string{"PS", "S", "PP"}:
		// Older encoders place the front pair before the center and may
		// encode the fourth channel as SCE 1 rather than a dedicated LFE.
		if lfe != 0 {
			return 0, 0, 0
		}
		cfg = single + 2*pair
		if cfg == 8 {
			cfg = 7
		}
		cfg |= PairFirst
	case [3]string{"SP", "", ""}:
		cfg = 3
	case [3]string{"SP", "", "S"}:
		cfg = 4
	case [3]string{"SP", "", "P"}, [3]string{"SP", "P", ""}:
		cfg = 5 + lfe
	case [3]string{"SP", "P", "P"}, [3]string{"SP", "", "PP"}:
		if lfe == 1 {
			cfg = 7
			if back == 2 {
				cfg = BackFirst
			}
		}
	}
	if cfg < 5 && lfe != 0 {
		return 0, 0, 0
	}
	return cfg, freq, end
}
