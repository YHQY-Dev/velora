package decode

import (
	"github.com/YHQY-Dev/velora/v2/stream"
)

type ChannelLayout = stream.ChannelLayout

func basicLayout(ch int) ChannelLayout {
	switch ch {
	case 1:
		return 4
	case 2:
		return 3
	}
	return 0
}
func Layout(c Codec, ch int) ChannelLayout { return layout(c, ch) }
func layout(c Codec, ch int) ChannelLayout {
	if ch <= 2 {
		return basicLayout(ch)
	}
	switch c {
	case CodecOpus, CodecFLAC:
		switch ch {
		case 3:
			return 7
		case 4:
			return 0x33
		case 5:
			return 0x37
		case 6:
			return 0x3f
		case 7:
			return 0x70f
		case 8:
			return 0x63f
		}
	case CodecAAC:
		switch ch {
		case 3:
			return 7
		case 4:
			return 0x107
		case 5:
			return 0x37
		case 6:
			return 0x3f
		case 8:
			return 0x63f
		}
	}
	return 0
}
