package stream

import (
	"math/bits"
	"strings"
)

// ChannelLayout uses WAVE speaker positions in increasing bit order. A mask
// cannot describe arbitrary permutations; unknown or noncanonical order is 0.
type ChannelLayout uint32

var speakers = [...]string{"FL", "FR", "FC", "LFE", "BL", "BR", "FLC", "FRC", "BC", "SL", "SR", "TC", "TFL", "TFC", "TFR", "TBL", "TBC", "TBR"}

func (l ChannelLayout) Valid(channels int) bool {
	return l != 0 && l>>len(speakers) == 0 && bits.OnesCount32(uint32(l)) == channels
}

// String returns the ordered labels separated by spaces, or empty if unknown.
func (l ChannelLayout) String() string {
	if l>>len(speakers) != 0 {
		return ""
	}
	var b strings.Builder
	for i, name := range speakers {
		if l&(1<<i) != 0 {
			if b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(name)
		}
	}
	return b.String()
}
