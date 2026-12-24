package pcm

import (
	"encoding/binary"
	"runtime"
	"testing"
)

func TestFloat16(t *testing.T) {
	src := make([]byte, 2*65536+1)[1:]
	for i := 0; i < 65536; i++ {
		binary.LittleEndian.PutUint16(src[i*2:], uint16(i))
	}
	for _, n := range []int{0, 1, 7, 8, 9, 15, 16, 17, 65535, 65536} {
		out := make([]float32, n+2)
		Float16(out[1:n+1], src)
		if out[0] != 0 || out[n+1] != 0 {
			t.Fatal("overflow")
		}
		for i, v := range out[1 : n+1] {
			if v != float32(int16(i))/32768 {
				t.Fatal(i, v)
			}
		}
	}
}
func BenchmarkFloat16(b *testing.B) {
	src := make([]byte, 8192)
	out := make([]float32, 4096)
	b.SetBytes(8192)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		Float16(out, src)
	}
	runtime.KeepAlive(out)
}
