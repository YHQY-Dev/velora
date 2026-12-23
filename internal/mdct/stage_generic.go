//go:build purego || (!amd64 && !arm64)

package mdct

const accelerated = false

func stage(work, roots *complex128, h, m int) { panic("unreachable") }
