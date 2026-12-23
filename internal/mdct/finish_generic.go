//go:build !amd64 || purego

package mdct

const vectorFinish = false

func finish(work, twist *complex128, out *float64, m int) { panic("unreachable") }
