package pcm

// Float24 normalizes signed, packed little-endian PCM without widening a
// whole block first. All S24 values are exactly representable in float32.
func Float24(dst []float32, src []byte) {
	src = src[:3*len(dst)]
	for i := normalize24(dst, src); i < len(dst); i++ {
		p := src[3*i:]
		v := int32(p[0])<<8 | int32(p[1])<<16 | int32(p[2])<<24
		dst[i] = float32(v) / (1 << 31)
	}
}
