//go:build !purego

package flac

//go:noescape
func restoreNEON(samples *int64, taps *int32, count, order int, shift uint, limit int64) bool

func restore(out, coeff []int64, shift uint, width int) error {
	order := len(coeff)
	if order < 5 || width > 32 {
		return restoreScalar(out, coeff, shift, width)
	}
	var taps [32]int32
	for i, c := range coeff {
		taps[order-1-i] = int32(c)
	}
	if !restoreNEON(&out[0], &taps[0], len(out)-order, order, shift, 1<<(width-1)) {
		return ErrInvalid
	}
	return nil
}

var stereoMask = [2][16]byte{{0, 1, 16, 17, 8, 9, 24, 25}, {0, 1, 2, 16, 17, 18, 8, 9, 10, 24, 25, 26}}

//go:noescape
func stereoNEON(dst *byte, left, right *int64, frames, depth, layout int, mask *[16]byte) bool

func packStereo(dst []byte, left, right []int64, depth, layout int) (int, error) {
	n := len(left) &^ 1
	if n == 0 || depth != 16 && depth != 24 {
		return 0, nil
	}
	if len(right) < n || len(dst) < n*(depth/4) {
		return 0, ErrInvalid
	}
	if !stereoNEON(&dst[0], &left[0], &right[0], n, depth, layout, &stereoMask[depth/8-2]) {
		return 0, ErrInvalid
	}
	return n, nil
}
