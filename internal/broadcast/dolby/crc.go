package dolby

var polynomial = func() (t [256]uint16) {
	for i := range t {
		c := uint16(i) << 8
		for j := 0; j < 8; j++ {
			if c&0x8000 != 0 {
				c = c<<1 ^ 0x8005
			} else {
				c <<= 1
			}
		}
		t[i] = c
	}
	return
}()

func checksum(p []byte) (c uint16) {
	for _, b := range p {
		c = c<<8 ^ polynomial[byte(c>>8)^b]
	}
	return
}
