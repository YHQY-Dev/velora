//go:build (!amd64 && !arm64) || purego

package flac

func restore(out, coeff []int64, shift uint, width int) error {
	return restoreScalar(out, coeff, shift, width)
}
