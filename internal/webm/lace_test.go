package webm

import "testing"

func TestLace(t *testing.T) {
	for _, tc := range []struct {
		kind   byte
		header string
		want   []string
	}{{0, "", []string{"abcdef"}}, {2, "\x02\x02\x01", []string{"ab", "c", "def"}}, {4, "\x02", []string{"ab", "cd", "ef"}}, {6, "\x02\x82\xbe", []string{"ab", "c", "def"}}} {
		r := new(Reader)
		reset := r.PageCheckpoint()
		if e := r.lace.parse([]byte(tc.header+"abcdef"), tc.kind, 100); e != nil {
			t.Fatal(e)
		}
		for i, w := range tc.want {
			p, e := r.Next()
			last := i == len(tc.want)-1
			if e != nil || string(p.Data) != w || (r.Padding == 100) != last || (r.PageCheckpoint() != nil) != last {
				t.Fatal(tc.kind, i, p, e)
			}
		}
		reset()
		if r.Padding != 0 {
			t.Fatal("padding retained")
		}
	}
}
func FuzzLace(f *testing.F) {
	f.Add([]byte("\x02\x82\xbeabcdef"))
	f.Fuzz(func(t *testing.T, p []byte) {
		if len(p) > 1<<18 {
			return
		}
		for _, kind := range []byte{0, 2, 4, 6} {
			r := new(Reader)
			if r.lace.parse(p, kind, 0) == nil {
				for r.lace.count > 0 {
					if len(r.pop().Data) == 0 {
						t.Fatal("empty packet")
					}
				}
			}
		}
	})
}
