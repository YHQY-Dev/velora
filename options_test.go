package velora_test

import (
	"bytes"
	v "github.com/YHQY-Dev/velora/v2"
	"io"
	"testing"
)

func TestPolicies(t *testing.T) {
	for _, data := range [][]byte{silentVorbis(), waveFile(1, 16, []byte{4, 0, 2, 0})} {
		for _, p := range []v.SeekPolicy{v.SeekBalanced, v.SeekFast, v.SeekLowMemory, v.SeekDisabled} {
			d, e := v.Open(bytes.NewReader(data), v.WithSeekPolicy(p), v.WithIndexBudget(1))
			if e != nil {
				t.Fatal(e)
			}
			a, e := io.ReadAll(d)
			if e != nil {
				t.Fatal(e)
			}
			e = v.SeekFrame(d, 0)
			if p == v.SeekDisabled {
				if e != v.ErrNotSeekable {
					t.Fatal(e)
				}
				continue
			}
			if e != nil {
				t.Fatal(e)
			}
			b, e := io.ReadAll(d)
			if e != nil || !bytes.Equal(a, b) {
				t.Fatal(p, e)
			}
		}
	}
	for _, opt := range []v.Option{{}, v.WithIndexBudget(0), v.WithSeekPolicy(255)} {
		if _, e := v.Open(nil, opt); e != v.ErrInvalidOption {
			t.Fatal(e)
		}
	}
}
