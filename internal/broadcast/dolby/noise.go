package dolby

// Noise carries the additive generator and spectral extension state across frames.
type Noise struct {
	words       [64]uint32
	cursor, spx uint32
}

// Zero-seed AVLFG initial conditions for interoperability with FFmpeg's
// default AC-3 decoder. Reproduce in groups i=8,12,...,60: start with a
// zero 16-byte buffer, replace bytes 0..4 by 0,0,0,0,i and take its MD5
// as the next buffer and four little-endian words. No runtime hash needed.
var initialWords = [64]uint32{8: 993487710, 4117489507, 3416434684, 2538713799, 1528817306, 2248869295, 723931338, 2460581808,
	1930815723, 2338490275, 769382579, 487165090, 1785050232, 3383897524, 2520251343, 3561126196,
	3012616885, 2460503346, 554741894, 631838767, 596809201, 3338159863, 1549482577, 3869751860,
	3596186405, 2771903455, 3414222132, 3941397212, 2612751313, 782810385, 2349256288, 1750707997,
	4049204814, 3256073478, 710768517, 3860978772, 3100351118, 3869544952, 2245517093, 2440927982,
	2975253779, 1540958685, 4138326705, 3287047978, 1377116941, 3803609047, 1881028327, 1409671879,
	3721083618, 2511890154, 514931866, 879118018, 2342815014, 3005606335, 703626569, 3381055288}

func (d *coreDecoder) dither() float32 {
	n := &d.random
	i := n.cursor
	n.cursor++
	x := n.words[(i-24)&63] + n.words[(i-55)&63]
	n.words[i&63] = x
	return float32(int32(((x>>8)*181)>>8)-181*32768) / (1 << 23)
}
