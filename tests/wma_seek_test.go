package tests

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"testing"

	v "github.com/YHQY-Dev/velora/v2"
	"github.com/YHQY-Dev/velora/v2/internal/broadcast/asf"
)

// FFmpeg only writes fixed WMA blocks. Keep its ASF packetization and replace
// each codec block with uncoded stereo frames. A nonempty tail is carried
// across superframes, so dropping the reservoir changes the sample count.
func wmaSeekFixture(t *testing.T, flags uint16) []byte {
	t.Helper()
	c := matrixCase{name: "WMA2", encoder: "wmav2", ext: "wma"}
	_, data := c.input(t)
	config, p, err := asf.Open(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	out := append([]byte(nil), data...)
	at := bytes.Index(data, config)
	if at < 0 || len(config) < 24 {
		t.Fatal("missing WMA2 config")
	}
	binary.LittleEndian.PutUint16(out[at+22:], flags)
	cursor := at + len(config)
	for {
		obj, err := p.Next(context.Background())
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		pos := bytes.Index(data[cursor:], obj)
		if pos < 0 {
			t.Fatal("expected contiguous ASF object")
		}
		at := cursor + pos
		cursor = at + len(obj)
		for i := at; i < cursor; i++ {
			out[i] = 0
		}
		if flags&2 != 0 {
			for i := at; i < cursor; i += p.CodecBlockBytes() {
				out[i] = 2 // one complete frame plus the preceding fragment
			}
		}
	}
	return out
}

func TestWMAHistorySeek(t *testing.T) {
	for name, flags := range map[string]uint16{"variable": 5, "reservoir": 3, "both": 7} {
		t.Run(name, func(t *testing.T) {
			data := wmaSeekFixture(t, flags)
			want, err := io.ReadAll(matrixOpen(t, data))
			if err != nil || len(want) < 16384 {
				t.Fatal(len(want), err)
			}
			for _, budget := range []int{1, 192 << 10, 4 << 20} {
				r := &rangeCounter{src: bytes.NewReader(data)}
				d, err := v.Open(io.NewSectionReader(r, 0, int64(len(data))), v.WithSeekPolicy(v.SeekFast), v.WithIndexBudget(budget))
				if err != nil {
					t.Fatal(err)
				}
				if n, err := io.Copy(io.Discard, d); err != nil || n != int64(len(want)) {
					t.Fatal(n, err)
				}
				for _, pct := range []int{91, 35, 86, 2, 91} {
					frame := len(want)/4*pct/100 + 3
					r.bytes = 0
					if err := v.SeekFrame(d, int64(frame)); err != nil {
						t.Fatal(budget, frame, err)
					}
					if budget == 4<<20 && pct == 91 && r.bytes >= int64(len(data))/2 {
						t.Fatal("replayed prefix", r.bytes, len(data))
					}
					got, err := io.ReadAll(d)
					if err != nil || !bytes.Equal(got, want[frame*4:]) {
						t.Fatal(budget, frame, len(got), len(want)-frame*4, err)
					}
				}
			}
		})
	}
}
