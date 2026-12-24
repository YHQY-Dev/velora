package tests

import (
	"bytes"
	"github.com/YHQY-Dev/velora/v2"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestWebM(t *testing.T) {
	for _, codec := range []string{"libopus", "libvorbis"} {
		t.Run(codec, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "test.webm")
			matrixFF(t, "-f", "lavfi", "-i", "anoisesrc=amplitude=0.08:seed=32:d=3.562:s=48000", "-ac", "2", "-c:a", codec, path)
			data, e := os.ReadFile(path)
			if e != nil {
				t.Fatal(e)
			}
			d := matrixOpen(t, data)
			got, e := io.ReadAll(d)
			if e != nil {
				t.Fatal(e)
			}
			randomSeeks(t, data, got)
			want := matrixFF(t, "-i", path, "-f", "s16le", "-")
			if len(got) != len(want) || len(got) == 0 {
				t.Fatal(len(got), len(want))
			}
			for _, frame := range []int64{123456, 1, 30000, 0} {
				if e := velora.SeekFrame(d, frame); e != nil {
					t.Fatal(e)
				}
				p, e := io.ReadAll(d)
				if e != nil || !bytes.Equal(p, got[frame*4:]) {
					t.Fatal(frame, e, len(p))
				}
			}
		})
	}
}
