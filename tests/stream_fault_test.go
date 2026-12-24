package tests

import (
	"bytes"
	"errors"
	v "github.com/YHQY-Dev/velora/v2"
	"io"
	"math/rand"
	"testing"
)

type intermittent struct {
	data  []byte
	rng   *rand.Rand
	fault error
}

func (r *intermittent) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, nil
	}
	k := r.rng.Intn(43)
	if k < len(p) {
		p = p[:k]
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	if len(r.data) == 0 {
		return n, r.fault
	}
	return n, nil
}
func TestStreamFaultReplay(t *testing.T) {
	fault := errors.New("stream disconnected")
	raw := append(livePCMHeader("AU"), make([]byte, 600)...)
	for _, size := range []int{0, 5, 8, 23, 24, 25, 624} {
		src := &intermittent{raw[:size], rand.New(rand.NewSource(int64(size))), fault}
		_, r, err := v.ProbeStream(src)
		want := fault
		if size == 0 {
			want = io.ErrNoProgress
		}
		if size < 24 && !errors.Is(err, want) || size >= 24 && err != nil {
			t.Fatal(size, err)
		}
		got, err := io.ReadAll(r)
		if !bytes.Equal(got, raw[:size]) || !errors.Is(err, want) {
			t.Fatal(size, len(got), err)
		}
	}
	for seed := int64(0); seed < 30; seed++ {
		src := &intermittent{raw, rand.New(rand.NewSource(seed)), io.EOF}
		_, r, err := v.ProbeStream(src)
		if err != nil {
			t.Fatal(err)
		}
		d, err := v.Open(r)
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(d)
		if err != nil || len(got) != 600 {
			t.Fatal(seed, len(got), err)
		}
	}
}
