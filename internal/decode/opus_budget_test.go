package decode

import (
	"testing"

	"github.com/YHQY-Dev/velora/v2/internal/opus"
)

func TestOpusHistoryBudget(t *testing.T) {
	for _, tc := range []struct {
		policy        SeekPolicy
		budget, limit int
	}{
		{SeekBalanced, 24 << 20, 18}, {SeekLowMemory, 24 << 20, 4}, {SeekFast, 0, 72},
		{SeekFast, 1, 1}, {SeekFast, 73 * 24576, 72}, {SeekFast, 3 << 20, 128}, {SeekFast, 48 << 20, 1024},
	} {
		d := seekOgg{oggStream: &oggStream{link: &oggLink{Reader: new(opus.Decoder), Rate: 48000, Channels: 2}}, options: options{policy: tc.policy, budget: tc.budget}}
		d.limitHistory()
		if d.index.limit != tc.limit {
			t.Fatal(tc, d.index.limit)
		}
	}
}
