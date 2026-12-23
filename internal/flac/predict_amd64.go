//go:build !purego

package flac

import "golang.org/x/sys/cpu"

//go:noescape
func restoreAVX2(samples, taps *int64, count, order int, shift uint, limit int64) bool

func restore(out, coeff []int64, shift uint, width int) error {
	order := len(coeff)
	// A side channel at 32-bit depth needs 33 bits; VPMULDQ takes signed
	// 32-bit operands. Each restored sample is checked before reuse.
	if order < 5 || width > 32 || !cpu.X86.HasAVX2 {
		return restoreScalar(out, coeff, shift, width)
	}
	var taps [32]int64
	for i, c := range coeff {
		taps[order-1-i] = c
	}
	if !restoreAVX2(&out[0], &taps[0], len(out)-order, order, shift, 1<<(width-1)) {
		return ErrInvalid
	}
	return nil
}
