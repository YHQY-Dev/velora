package playback_test

import (
	"github.com/YHQY-Dev/velora"
	"github.com/YHQY-Dev/velora/metadata"
	"github.com/YHQY-Dev/velora/playback"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise the join on actual decoder EOF boundaries. No PCM leaves memory.
func TestLibraryJoin(t *testing.T) {
	root := os.Getenv("VELORA_LIBRARY")
	if root == "" {
		t.Skip("set VELORA_LIBRARY")
	}
	type format struct{ rate, channels int }
	type album struct {
		format
		title, artist string
	}
	seen := map[album]string{}
	compatible := map[format]string{}
	var paths, fallback []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if !entry.Type().IsRegular() || !strings.EqualFold(filepath.Ext(path), ".flac") {
			return nil
		}
		f, e := os.Open(path)
		if e != nil {
			return e
		}
		defer f.Close()
		tag, e := metadata.Read(f)
		if e != nil {
			return nil
		}
		d, e := velora.OpenFloat32(f)
		if e != nil {
			return e
		}
		info := d.Info()
		fmt := format{info.SampleRate, info.Channels}
		if first := compatible[fmt]; first != "" && fallback == nil {
			fallback = []string{first, path}
		}
		compatible[fmt] = path
		if tag.Album == "" {
			return nil
		}
		key := album{fmt, tag.Album, tag.AlbumArtist}
		if first := seen[key]; first != "" {
			paths = []string{first, path}
			return fs.SkipAll
		}
		seen[key] = path
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if paths == nil {
		paths = fallback
		t.Log("no matching album tags: checking two compatible tracks only")
	}
	if len(paths) != 2 {
		t.Skip("need two same-format FLAC tracks")
	}
	open := func(path string) velora.FloatDecoder {
		f, e := os.Open(path)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { f.Close() })
		d, e := velora.OpenFloat32(f)
		if e != nil {
			t.Fatal(e)
		}
		return d
	}
	a, b := open(paths[0]), open(paths[1])
	o, e := playback.NewGapless([]velora.FloatDecoder{a, b}, a.Info().SampleRate, nil, 1)
	if e != nil {
		t.Fatal(e)
	}
	var want, got [8191]float32
	for _, path := range paths {
		d := open(path)
		for {
			n, e := d.Read(want[:])
			for pos := 0; pos < n; {
				m, err := o.Read(got[pos:n])
				pos += m
				if err != nil && !(err == io.EOF && pos == n) {
					t.Fatal(err)
				}
				if m == 0 {
					t.Fatal(io.ErrNoProgress)
				}
			}
			for i, v := range want[:n] {
				if got[i] != v {
					t.Fatal("sample mismatch", i)
				}
			}
			if e == io.EOF {
				break
			}
			if e != nil {
				t.Fatal(e)
			}
		}
	}
	if n, e := o.Read(got[:]); n != 0 || e != io.EOF {
		t.Fatal(n, e)
	}
}
