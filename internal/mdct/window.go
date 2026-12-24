package mdct

import "runtime"

// Overlap adds the rising half to the saved tail and saves the falling
// half for the next block. Both windows are stored in rising order.
func Overlap(w, previous, left, right, out []float64, scale float64) {
	n := len(out)
	w = w[:2*n]
	OverlapTail(w[:n], w[n:], previous, left, right, out, scale)
}

// OverlapTail also supports CELT's reduced overlap, where the two
// windowed regions are separated by unwindowed transform samples.
func OverlapTail(w, tail, previous, left, right, out []float64, scale float64) {
	n := len(out)
	w = w[:n]
	tail = tail[:n]
	previous = previous[:n]
	left = left[:n]
	right = right[:n]
	if (vectorFinish || runtime.GOARCH == "arm64") && accelerated && n > 0 && n%4 == 0 {
		window(&w[0], &previous[0], &left[0], &right[0], &out[0], n, scale, &tail[0])
		return
	}
	for i := range out {
		out[i] = previous[i] + w[i]*(left[i]*scale)
		previous[i] = tail[i] * (right[n-1-i] * scale)
	}
}
