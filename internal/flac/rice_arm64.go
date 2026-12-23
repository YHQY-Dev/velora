//go:build !purego

package flac

func foldCRC(crc uint16, data []byte) (uint16, []byte) { return crc, data }

//go:noescape
func riceWords(data *byte, last int, out *int64, count, k, start int) (used, decoded int)

func riceSpan(data []byte, out []int64, k, start int) (int, int) {
	if k > 24 || len(data) < 8 || len(out) < 4 {
		return 0, 0
	}
	return riceWords(&data[0], len(data)-8, &out[0], len(out), k, start)
}
