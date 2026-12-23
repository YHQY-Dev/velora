package main

import "testing"

func TestRules(t *testing.T) {
	var base [5]sample
	for i := range base {
		base[i] = sample{100, 100, 4, 4096}
	}
	for _, tc := range []struct {
		name  string
		count int
		value sample
		ok    bool
	}{{"boundary", 5, sample{112, 110, 4, 4096}, true}, {"noise", 3, sample{120, 100, 4, 4096}, true}, {"slow", 4, sample{113, 100, 4, 4096}, false}, {"memory", 3, sample{100, 111, 4, 4096}, false}, {"allocations", 3, sample{100, 100, 5, 4096}, false}, {"pcm", 1, sample{90, 100, 4, 4094}, false}} {
		t.Run(tc.name, func(t *testing.T) {
			b := base
			for i := 0; i < tc.count; i++ {
				b[i] = tc.value
			}
			if msg, ok := compare(tc.name, base[:], b[:]); ok != tc.ok {
				t.Fatal(msg)
			}
		})
	}
}
