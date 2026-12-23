package flac

import "math/bits"

// Frame headers are byte-aligned and carry a second, independent CRC.
type frameHeader struct {
	b   *bitReader
	crc byte
}

func (h *frameHeader) octet() int {
	v := byte(h.b.take(8))
	h.crc ^= v
	for i := 0; i < 8; i++ {
		if h.crc&128 != 0 {
			h.crc = h.crc<<1 ^ 7
		} else {
			h.crc <<= 1
		}
	}
	return int(v)
}
func (h *frameHeader) word() int { return h.octet()<<8 | h.octet() }

// RFC 9639 §9.1.5 uses a UTF-8-like encoding extended to 36 bits.
func (h *frameHeader) number(variable bool) (uint64, bool) {
	first := byte(h.octet())
	count := bits.LeadingZeros8(^first)
	if count == 0 {
		return uint64(first), true
	}
	if count == 1 || count == 8 || count == 7 && !variable {
		return 0, false
	}
	x := uint64(first & ((1 << (7 - count)) - 1))
	for i := 1; i < count; i++ {
		v := h.octet()
		if v&0xc0 != 0x80 {
			return 0, false
		}
		x = x<<6 | uint64(v&63)
	}
	minBits := [...]int{0, 0, 7, 11, 16, 21, 26, 31}
	return x, x >= 1<<minBits[count]
}

func (r *Reader) header(b *bitReader) (int, int, error) {
	h := frameHeader{b: b}
	sync := h.word()
	sizes, mode := h.octet(), h.octet()
	if b.err != nil {
		return 0, 0, b.err
	}
	if sync>>1 != 0x7ffc || mode&1 != 0 || mode>>4 > 10 || sizes>>4 == 0 || sizes&15 == 15 {
		return 0, 0, ErrInvalid
	}
	variable := sync&1 != 0
	number, ok := h.number(variable)
	if b.err != nil {
		return 0, 0, b.err
	}
	if !ok || (r.frames > 0 && variable != r.variable) || (variable && number != r.decoded) || (!variable && number != r.frames) {
		return 0, 0, ErrInvalid
	}
	r.variable = variable
	sizeCode := sizes >> 4
	var n int
	switch {
	case sizeCode == 1:
		n = 192
	case sizeCode <= 5:
		n = 576 << (sizeCode - 2)
	case sizeCode == 6:
		n = h.octet() + 1
	case sizeCode == 7:
		n = h.word() + 1
	default:
		n = 256 << (sizeCode - 8)
	}
	rates := [...]int{r.Rate, 88200, 176400, 192000, 8000, 16000, 22050, 24000, 32000, 44100, 48000, 96000}
	var rate int
	switch code := sizes & 15; code {
	case 12:
		rate = h.octet() * 1000
	case 13:
		rate = h.word()
	case 14:
		rate = h.word() * 10
	default:
		rate = rates[code]
	}
	h.octet()
	if b.err != nil {
		return 0, 0, b.err
	}
	if h.crc != 0 || mode&14 == 6 {
		return 0, 0, ErrInvalid
	}
	layout := mode >> 4
	channels := layout + 1
	if layout >= 8 {
		channels = 2
	}
	depth := [...]int{r.Depth, 8, 12, 0, 16, 20, 24, 32}[(mode>>1)&7]
	if channels != r.Channels || rate != r.Rate || depth != r.Depth {
		return 0, 0, ErrUnsupported
	}
	return n, layout, nil
}
