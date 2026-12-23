//go:build !purego

package flac

import "golang.org/x/sys/cpu"

// The two halves of a 128-bit block advance by 128 and 192 bits.
// Four independent streams advance by 512 and 576 bits instead.
var advances = func() (a [4]uint64) {
	for i, n := range []int{128, 192, 512, 576} {
		v := uint16(1)
		for j := 0; j < n/8; j++ {
			v = v<<8 ^ crc16Table[v>>8]
		}
		a[i] = uint64(v)
	}
	return
}()

//go:noescape
func foldBlocks(data *byte, n int, initial uint64, powers *[4]uint64, result *[16]byte)

func foldCRC(crc uint16, data []byte) (uint16, []byte) {
	if !cpu.X86.HasPCLMULQDQ || !cpu.X86.HasSSSE3 {
		return crc, data
	}
	n := len(data) &^ 63
	var block [16]byte
	foldBlocks(&data[0], n, uint64(crc>>8)|uint64(byte(crc))<<8, &advances, &block)
	return checksumBytes(0, block[:]), data[n:]
}

func hasLZCNT() bool

var fastRice = cpu.X86.HasBMI2 && hasLZCNT()

//go:noescape
func riceWords(data *byte, last int, out *int64, count, k, start int) (used, decoded int)

func riceSpan(data []byte, out []int64, k, start int) (int, int) {
	if !fastRice || k > 24 || len(data) < 8 || len(out) < 4 {
		return 0, 0
	}
	return riceWords(&data[0], len(data)-8, &out[0], len(out), k, start)
}
