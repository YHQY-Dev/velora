package tests

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/YHQY-Dev/velora/v2"
)

// TestLocalLibrary is opt-in. No media or file names are uploaded. Test
// numbers follow lexical walk order; a failure names the local input.
func TestLocalLibrary(t *testing.T) {
	root := os.Getenv("VELORA_LIBRARY")
	if root == "" {
		t.Skip("set VELORA_LIBRARY to a local test collection")
	}
	var files, passed int
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".mp3", ".wav", ".flac", ".ogg", ".opus", ".oga", ".ape", ".wv", ".m4a", ".aac", ".aiff", ".aif", ".aifc", ".tta", ".w64", ".au", ".caf", ".dsf", ".dff", ".webm", ".mpc", ".tak", ".ac3", ".eac3", ".wma", ".asf", ".mka":
		default:
			return nil
		}
		files++
		if t.Run(fmt.Sprintf("file%06d", files), func(t *testing.T) {
			f, e := os.Open(path)
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			d, e := velora.Open(f)
			if e != nil {
				t.Fatal(path, e)
			}
			format := d.Format()
			width := int64(format.Channels * format.BitsPerSample / 8)
			n, e := io.Copy(io.Discard, d)
			if e != nil || width <= 0 || n%width != 0 {
				t.Fatal(path, n, e, format)
			}
			if total := d.Info().TotalFrames; total >= 0 && total != n/width {
				t.Fatal(path, "length", total, n/width)
			}
			if n < 4096 {
				return
			}
			frame := (n - 4096) / width * 3 / 4
			if e := velora.SeekFrame(d, frame); e != nil {
				t.Fatal(path, e)
			}
			var got, want [4096]byte
			if _, e := io.ReadFull(d, got[:]); e != nil {
				t.Fatal(path, e)
			}
			if _, e := f.Seek(0, io.SeekStart); e != nil {
				t.Fatal(e)
			}
			linear, e := velora.Open(f)
			if e != nil {
				t.Fatal(path, e)
			}
			if _, e := io.CopyN(io.Discard, linear, frame*width); e != nil {
				t.Fatal(path, e)
			}
			if _, e := io.ReadFull(linear, want[:]); e != nil || !bytes.Equal(got[:], want[:]) {
				t.Fatal(path, "seek mismatch", frame, e)
			}
		}) {
			passed++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files == 0 {
		t.Fatal("no recognized audio files")
	}
	t.Logf("decoded and checked %d/%d files", passed, files)
}
