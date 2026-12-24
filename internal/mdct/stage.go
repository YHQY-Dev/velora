//go:build (amd64 || arm64) && !purego

package mdct

import (
	"golang.org/x/sys/cpu"
	"runtime"
)

var accelerated = runtime.GOARCH == "arm64" || cpu.X86.HasAVX2

// stage applies m/(2*h) groups of h complex butterflies, h a multiple of four.
//
//go:noescape
func stage(work, roots *complex128, h, m int)
