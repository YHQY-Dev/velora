//go:build (!amd64 && !arm64) || purego

package pcm

func accelerate(_ []byte, _, _ []float64, _ float64, _ bool) int { return 0 }
