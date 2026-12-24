package pcm

import (
	"runtime"
	"testing"
)

func TestFloat24(t *testing.T) {
	src := make([]byte, 3*4097+1)[1:]
	var values [4097]int32
	for i := range values {
		x := int32(i*123479) & 0xffffff
		if i < 4 {
			x = []int32{0, 1, 0x800000, 0x7fffff}[i]
		}
		values[i] = x << 8 >> 8
		src[3*i], src[3*i+1], src[3*i+2] = byte(x), byte(x>>8), byte(x>>16)
	}
	for _, n := range []int{0, 1, 7, 8, 9, 15, 16, 17, 4097} {
		out := make([]float32, n+2)
		Float24(out[1:n+1], src[:n*3])
		if out[0] != 0 || out[n+1] != 0 {
			t.Fatal(n)
		}
		for i, x := range out[1 : n+1] {
			if x != float32(values[i])/(1<<23) {
				t.Fatal(n, i, x, values[i])
			}
		}
	}
}
func BenchmarkFloat24(b *testing.B) {
	src := make([]byte, 3*4096)
	out := make([]float32, 4096)
	b.ReportAllocs()
	b.SetBytes(int64(len(src)))
	for i := 0; i < b.N; i++ {
		Float24(out, src)
	}
	runtime.KeepAlive(out)
}
