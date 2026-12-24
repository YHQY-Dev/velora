package layer3

import "testing"

func TestBoundedReservoirIndex(t *testing.T) {
	r := Reader{frameHeader: frameHeader{granules: 2, size: 100}, saved: 1}
	r.EnableSeek(nil, 100)
	for i := int64(0); i < 50000; i++ {
		r.position = i * 1152
		r.storage[0] = byte(i)
		r.record()
		if cap(r.index.points) > 128 {
			t.Fatal("unbounded index")
		}
	}
	if r.index.points[0].position != 0 || r.index.stride <= 48*1152 {
		t.Fatal("thinning lost origin or did not run")
	}
	for i, p := range r.index.points {
		if p.position != int64(i)*r.index.stride || p.offset != 100*(p.position/1152) || p.reservoir[0] != byte(p.position/1152) {
			t.Fatal("wrong reservoir", i)
		}
	}
}
