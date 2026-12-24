package metadata

import "testing"

func TestAlbumPeak(t *testing.T) {
	g := ReplayGain{AlbumGain: "+12 dB", AlbumPeak: "1.25", TrackGain: "-3", TrackPeak: "0.5"}
	if v, ok := g.Scale(true, true); !ok || v != 0.8 {
		t.Fatal(v, ok)
	}
	g.AlbumPeak = ""
	if v, ok := g.Scale(true, true); !ok || v != 2 {
		t.Fatal(v, ok)
	}
	if v, ok := g.Scale(true, false); !ok || v < 3.98 {
		t.Fatal(v, ok)
	}
}
