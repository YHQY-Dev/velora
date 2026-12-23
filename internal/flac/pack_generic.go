//go:build (!amd64 && !arm64) || purego

package flac

func packStereo(dst []byte, left, right []int64, depth, layout int) (int, error) { return 0, nil }
