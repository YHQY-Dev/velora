package flac

import (
	"bufio"
	"math/bits"
)

// Each byte enters the frame CRC exactly once, including header and footer.
// A complete codeword has zero remainder (RFC 9639 §§9.1.8, 9.3).
var crc16Table = func() (t [256]uint16) {
	for i := range t {
		v := uint16(i) << 8
		for j := 0; j < 8; j++ {
			if v&0x8000 != 0 {
				v = v<<1 ^ 0x8005
			} else {
				v <<= 1
			}
		}
		t[i] = v
	}
	return
}()

type bitReader struct {
	src      *bufio.Reader
	crc      uint16
	consumed int64
	cache    uint64
	left     int
	err      error
}

func (b *bitReader) load() {
	v, err := b.src.ReadByte()
	if err != nil {
		b.err = truncated(err)
		return
	}
	b.consumed++
	b.crc = b.crc<<8 ^ crc16Table[byte(b.crc>>8)^v]
	b.cache = b.cache<<8 | uint64(v)
	b.left += 8
}

// take reads at most 33 bits, MSB first. Only the low left bits are live.
func (b *bitReader) take(n int) uint64 {
	for b.left < n && b.err == nil {
		b.load()
	}
	if b.err != nil {
		return 0
	}
	b.left -= n
	return b.cache >> b.left & ((1 << n) - 1)
}

func (b *bitReader) signed(n int) int64 { return int64(b.take(n)<<(64-n)) >> (64 - n) }

func (b *bitReader) unary(limit uint64) uint64 {
	var zeros uint64
	for b.err == nil {
		if b.left == 0 {
			b.load()
			if b.err != nil {
				break
			}
		}
		run := bits.LeadingZeros8(byte(b.cache << (8 - b.left)))
		if run > b.left {
			run = b.left
		}
		zeros += uint64(run)
		if zeros > limit {
			b.err = ErrInvalid
			break
		}
		b.left -= run
		if b.left > 0 {
			b.left--
			return zeros
		}
	}
	return 0
}
