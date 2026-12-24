//go:build (!amd64 && !arm64) || purego

package pcm

func normalize24(_ []float32, _ []byte) int { return 0 }

func normalize16(_ []float32, _ []byte) int { return 0 }

func accelerateFloat(_ []byte, _, _ []float64, _ float64) int { return 0 }

func accelerate(_ []byte, _, _ []float64, _ float64, _ bool) int { return 0 }
