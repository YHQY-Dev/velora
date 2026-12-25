package flac

import (
	"bufio"
	"bytes"
	"math/rand"
	"testing"
)

func TestCRCSpans(t *testing.T) {
	rng := rand.New(rand.NewSource(32))
	buf := make([]byte, 33000)
	rng.Read(buf)
	for n := 0; n < len(buf)-16; n += 1 + n/256 {
		data := buf[n%16:][:n]
		v := uint16(rng.Uint32())
		want := v
		for _, x := range data {
			want = want<<8 ^ crc16Table[byte(want>>8)^x]
		}
		if got := checksum(v, data); got != want {
			t.Fatalf("%d: %x != %x", n, got, want)
		}
	}
}

func TestRiceMatchesBitReader(t *testing.T) {
	rng := rand.New(rand.NewSource(41))
	for k := 0; k <= 30; k++ {
		for skip := 0; skip < 8; skip++ {
			data := make([]byte, 4096)
			rng.Read(data)
			if k <= 24 {
				// Force repeated short-word fallbacks among ordinary groups.
				// Even at k=24 these runs fit the residual range.
				for start := 8; start < len(data)-17; start += 113 {
					for i := start; i < start+17; i++ {
						data[i] = 0
					}
				}
			} else {
				for i := range data {
					data[i] |= 0xaa
				}
			}
			makeReader := func() *bitReader {
				b := &bitReader{src: bufio.NewReaderSize(bytes.NewReader(data), 127)}
				b.take(skip)
				return b
			}
			slow, fast := makeReader(), makeReader()
			got := make([]int64, 800)
			if err := fast.rice(got, k); err != nil {
				t.Fatal(k, skip, err)
			}
			for i, v := range got {
				u := slow.unary(0xffffffff>>k)<<k | slow.take(k)
				if slow.err != nil || v != int64(u>>1)^-int64(u&1) {
					t.Fatalf("k=%d skip=%d i=%d err=%v", k, skip, i, slow.err)
				}
			}
			if slow.take(17) != fast.take(17) || slow.crc != fast.crc || slow.left != fast.left || slow.consumed != fast.consumed {
				t.Fatalf("state after %d/%d", k, skip)
			}
		}
	}
}

func TestStereoPacking(t *testing.T) {
	rng := rand.New(rand.NewSource(37))
	for _, depth := range []int{16, 24, 32} {
		for n := 1; n <= 67; n++ {
			r := Reader{Depth: depth, Channels: 2, samples: make([]int64, 2*n), pcm: make([]byte, 2*n*(depth/8))}
			var want []byte
			for i := 0; i < n; i++ {
				for c := 0; c < 2; c++ {
					v := rng.Int63n(1<<depth) - (1 << (depth - 1))
					r.samples[c*n+i] = v
					for j := 0; j < depth; j += 8 {
						want = append(want, byte(v>>j))
					}
				}
			}
			if err := r.interleave(n, 1); err != nil || !bytes.Equal(want, r.pcm) {
				t.Fatalf("%d/%d %v", depth, n, err)
			}
			r.samples[0] = 1 << (depth - 1)
			if r.interleave(n, 1) != ErrInvalid {
				t.Fatal("overflow")
			}
			r.samples[0] = -(1 << (depth - 1)) - 1
			if r.interleave(n, 1) != ErrInvalid {
				t.Fatal("underflow")
			}
		}
	}
}
