// Package pcm converts planar transform output to interleaved signed PCM.
package pcm

import (
	"encoding/binary"
	"math"
)

// Stereo writes len(left) frames. AAC uses ties-to-even, Vorbis and Opus
// round halfway cases away from zero.
func Stereo(dst []byte, left, right []float64, gain float64, even bool) {
	n := len(left)
	right = right[:n]
	dst = dst[:4*n]
	i := accelerate(dst, left, right, gain, even)
	for ; i < n; i++ {
		binary.LittleEndian.PutUint16(dst[4*i:], sample(left[i]*gain, even))
		binary.LittleEndian.PutUint16(dst[4*i+2:], sample(right[i]*gain, even))
	}
}

// FloatStereo stores normalized samples without clipping or integer rounding.
func FloatStereo(dst []byte, left, right []float64, gain float64) {
	n := len(left)
	right = right[:n]
	dst = dst[:8*n]
	for i := accelerateFloat(dst, left, right, gain); i < n; i++ {
		v := left[i]
		binary.LittleEndian.PutUint32(dst[8*i:], math.Float32bits(float32(v*gain)))
		binary.LittleEndian.PutUint32(dst[8*i+4:], math.Float32bits(float32(right[i]*gain)))
	}
}

// Float16 normalizes signed little-endian samples without intermediate storage.
func Float16(dst []float32, src []byte) {
	src = src[:len(dst)*2]
	i := normalize16(dst, src)
	for ; i < len(dst); i++ {
		dst[i] = float32(int16(binary.LittleEndian.Uint16(src[2*i:]))) / 32768
	}
}
func sample(x float64, even bool) uint16 {
	if x > 32767 {
		x = 32767
	} else if x < -32768 {
		x = -32768
	}
	if even {
		return uint16(int16(math.RoundToEven(x)))
	}
	return uint16(int16(math.Round(x)))
}
