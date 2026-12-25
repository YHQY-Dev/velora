//go:build amd64 && !purego

package flac

import "golang.org/x/sys/cpu"

//go:noescape
func packAVX2(dst *byte, left, right *int64, frames, depth, layout int) bool

func packStereo(dst []byte, left, right []int64, depth, layout int) (int, error) {
	n := len(left) &^ 3
	if n == 0 || !cpu.X86.HasAVX2 || (depth != 16 && depth != 24 && depth != 32) {
		return 0, nil
	}
	if len(right) < n || len(dst) < n*(depth/4) {
		return 0, ErrInvalid
	}
	if !packAVX2(&dst[0], &left[0], &right[0], n, depth, layout) {
		return 0, ErrInvalid
	}
	return n, nil
}
