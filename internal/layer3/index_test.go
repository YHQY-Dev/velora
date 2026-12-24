package layer3

import (
	"bytes"
	"testing"
)

func TestBoundedReservoirIndex(t *testing.T) {
	for _, limit := range []int{1, 2, 14, 16, 18, 32, 128, 512} {
		r := Reader{frameHeader: frameHeader{granules: 2, size: 100, Rate: 44100}, saved: 511}
		r.EnableSeek(nil, 107)
		r.ConfigureIndex(limit, 4)
		s := r.index
		for i := int64(0); i < 50000; i++ {
			r.position = i * 1152
			r.storage[510] = byte(i)
			r.record()
			if s.count >= limit {
				t.Fatal("unbounded index", limit)
			}
		}
		slots := 0
		for _, block := range s.blocks {
			slots += len(block)
		}
		if slots != limit-1 || s.origin != 7 || limit > 1 && s.stride <= 48*1152 {
			t.Fatal("capacity or thinning", limit, slots, s.stride)
		}
		for i := 0; i < s.count; i++ {
			p := s.at(i)
			if p.position != int64(i+1)*s.stride || p.offset != 7+100*(p.position/1152) || p.reservoir[510] != byte(p.position/1152) {
				t.Fatal("wrong reservoir", limit, i)
			}
		}
	}
}

func TestLazySynthesis(t *testing.T) {
	for _, mono := range []bool{false, true} {
		for _, floating := range []bool{false, true} {
			var packet [417]byte
			copy(packet[:], []byte{0xff, 0xfb, 0x90, 0})
			if mono {
				packet[3] = 0xc0
			}
			src := bytes.NewReader(packet[:])
			r, err := Open(src)
			if err != nil {
				t.Fatal(err)
			}
			if floating {
				r.EnableFloat()
			}
			r.EnableSeek(src, 417)
			if err = r.SeekFrame(0); err != nil || r.filters != nil || r.pcm != nil || r.floats != nil {
				t.Fatal("eager allocation", err)
			}
			if err = r.next(); err != nil {
				t.Fatal(err)
			}
			if len(r.filters) != r.Channels || floating != (r.pcm == nil) || floating != (r.floats != nil) {
				t.Fatal("unexpected buffers")
			}
		}
	}
}
