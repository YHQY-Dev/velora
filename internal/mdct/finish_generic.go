//go:build !amd64 || purego

package mdct

const vectorFinish = false

func rotate(work, twist *complex128, in *float64, order *int, m int) { panic("unreachable") }

func finish(work, twist *complex128, out *float64, m int) { panic("unreachable") }
