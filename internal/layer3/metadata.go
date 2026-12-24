package layer3

import "encoding/binary"

// Metadata describes the optional first-frame VBR tag. Counts of zero
// indicate missing fields. Delay and padding are per-channel sample counts.
type Metadata struct {
	Tag, Encoder             string
	Frames, Bytes            uint32
	EncoderDelay, EndPadding int
	Gapless                  bool
}

// Frame counts are hints, never allocation sizes. Only a valid encoder
// extension with a known end permits trimming on a non-seekable stream.
func (r *frameHeader) metadata() bool {
	p := r.packet[:r.size-4]
	u32 := binary.BigEndian.Uint32
	if len(p) >= 50 && string(p[32:36]) == "VBRI" && binary.BigEndian.Uint16(p[36:]) == 1 {
		r.Info = Metadata{Tag: "VBRI", Bytes: u32(p[42:]), Frames: u32(p[46:])}
		return true
	}
	k := r.side
	if r.header[1]&1 == 0 && k >= 2 && len(p) >= k+2 && (string(p[k-2:k+2]) == "Xing" || string(p[k-2:k+2]) == "Info") {
		k -= 2
	}
	if len(p) < k+8 {
		return false
	}
	var tag string
	switch string(p[k : k+4]) {
	case "Xing":
		tag = "Xing"
	case "Info":
		tag = "Info"
	default:
		return false
	}
	flags := u32(p[k+4:])
	p = p[k+8:]
	m := Metadata{Tag: tag}
	for i, n := range []int{4, 4, 100, 4} {
		if flags&(1<<i) == 0 {
			continue
		}
		if len(p) < n {
			return false
		}
		switch i {
		case 0:
			m.Frames = u32(p)
		case 1:
			m.Bytes = u32(p)
		}
		p = p[n:]
	}
	if len(p) >= 24 {
		switch string(p[:4]) {
		case "LAME", "Lavc", "Lavf":
			m.Encoder = string(p[:9])
			m.EncoderDelay = int(p[21])<<4 | int(p[22]>>4)
			m.EndPadding = int(p[22]&15)<<8 | int(p[23])
			const latency = 529
			start := int64(m.EncoderDelay + latency)
			end := int64(m.Frames)*int64(576*r.granules) - int64(m.EndPadding-latency)
			if m.EndPadding >= latency && m.EndPadding < 4095 && m.EncoderDelay < 4095 && start < end {
				r.skip, r.stop = start, end
				m.Gapless = true
			}
		}
	}
	r.Info = m
	return true
}
