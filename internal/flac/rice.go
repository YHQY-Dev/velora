package flac

import (
	"encoding/binary"
	"math/bits"
)

// Read from the current buffered span without fetching speculative bytes
// from the source. Only bytes actually used are committed to the frame CRC.
func (b *bitReader) rice(out []int64, k int) error {
	mask := uint64(1)<<k - 1
	for len(out) > 0 {
		data, _ := b.src.Peek(b.src.Buffered())
		used := -b.left
		for len(data) >= 8 && used>>3 <= len(data)-8 && len(out) > 0 {
			var word uint64
			skip := 0
			if used < 0 {
				word = b.cache<<(64+used) | binary.BigEndian.Uint64(data)>>(-used)
			} else {
				skip = used & 7
				word = binary.BigEndian.Uint64(data[used>>3:]) << skip
			}
			// Consume multiple complete codes before loading the next word.
			// Never commit a partial unary prefix across a refill.
			available := 64 - skip
			start := used
			for len(out) > 0 && available > k {
				zeros := bits.LeadingZeros64(word)
				width := zeros + 1 + k
				if width > available {
					break
				}
				u := uint64(zeros)<<k | (word>>uint(64-width))&mask
				if u >= 0xffffffff {
					return ErrInvalid
				}
				out[0] = int64(u>>1) ^ -int64(u&1)
				out = out[1:]
				used += width
				available -= width
				word <<= uint(width)
			}
			if used == start {
				break
			}
			if start <= 0 && used > 0 {
				if end, n := riceSpan(data, out, k, used); n > 0 {
					used = end
					out = out[n:]
				}
			}
		}
		n := (used + 7) >> 3
		b.left = n*8 - used
		if n > 0 {
			b.cache = uint64(data[n-1])
			b.crc = checksum(b.crc, data[:n])
			b.consumed += int64(n)
			_, _ = b.src.Discard(n)
		}
		if len(out) == 0 {
			break
		}
		// A long unary run, a short buffer or a code straddling a refill.
		q := b.unary(0xffffffff >> k)
		u := q<<k | b.take(k)
		if b.err != nil {
			return b.err
		}
		if u == 0xffffffff {
			return ErrInvalid
		}
		out[0] = int64(u>>1) ^ -int64(u&1)
		out = out[1:]
	}
	return nil
}

// table[i] advances one input byte followed by i zero bytes.
var crcAdvance = func() (table [8][256]uint16) {
	table[0] = crc16Table
	for i := 1; i < len(table); i++ {
		for j, v := range table[i-1] {
			table[i][j] = v<<8 ^ crc16Table[v>>8]
		}
	}
	return
}()

func checksum(crc uint16, data []byte) uint16 {
	if len(data) >= 256 {
		crc, data = foldCRC(crc, data)
	}
	return checksumBytes(crc, data)
}

func checksumBytes(crc uint16, data []byte) uint16 {
	for len(data) >= 8 {
		v := crc ^ binary.BigEndian.Uint16(data)
		crc = crcAdvance[7][v>>8] ^ crcAdvance[6][byte(v)] ^ crcAdvance[5][data[2]] ^ crcAdvance[4][data[3]] ^ crcAdvance[3][data[4]] ^ crcAdvance[2][data[5]] ^ crcAdvance[1][data[6]] ^ crcAdvance[0][data[7]]
		data = data[8:]
	}
	for _, v := range data {
		crc = crc<<8 ^ crc16Table[byte(crc>>8)^v]
	}
	return crc
}
