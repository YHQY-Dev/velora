//go:build (!amd64 && !arm64) || purego

package flac

func foldCRC(crc uint16, data []byte) (uint16, []byte) { return crc, data }

func riceSpan(data []byte, out []int64, k, start int) (int, int) { return 0, 0 }
