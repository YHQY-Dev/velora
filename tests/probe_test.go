package tests

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	v "github.com/YHQY-Dev/velora/v2"
)

type failedAt struct{ err error }

func (f failedAt) ReadAt([]byte, int64) (int, error) { return 0, f.err }
func TestProbeContract(t *testing.T) {
	data := waveFile(2, 16, make([]byte, 400))
	r := bytes.NewReader(data)
	r.Seek(9, 0)
	m, e := v.Probe(r, r.Size())
	pos, _ := r.Seek(0, 1)
	if e != nil || pos != 9 || m.Container != v.ContainerWAVE || len(m.Tracks) != 1 || m.Tracks[0].Channels != 2 {
		t.Fatal(m, e, pos)
	}
	if _, e = v.Probe(r, 3); !errors.Is(e, v.ErrTruncated) {
		t.Fatal(e)
	}
	fail := errors.New("input unavailable")
	if _, e = v.Probe(failedAt{fail}, 128); !errors.Is(e, fail) || !v.IsInputError(e) {
		t.Fatal(e)
	}
	if _, e = v.Open(bytes.NewReader(data), v.WithTrack(1)); !errors.Is(e, v.ErrTrackRange) {
		t.Fatal(e)
	}
	if _, e = v.Open(bytes.NewReader(data), v.WithTrack(-1)); !errors.Is(e, v.ErrInvalidOption) {
		t.Fatal(e)
	}
	for mask, labels := range map[v.ChannelLayout]string{0: "", 0x3f: "FL FR FC LFE BL BR", 0x60f: "FL FR FC LFE SL SR", 1 << 31: ""} {
		if mask.String() != labels || mask.Valid(6) != (labels != "") {
			t.Fatal(mask)
		}
	}
	f, e := v.OpenFloat32(bytes.NewReader(data))
	if e != nil {
		t.Fatal(e)
	}
	s := f.Info()
	if s.SourceRate != s.SampleRate || s.NominalBitrate != int64(s.SampleRate)*32 || s.TotalFrames != 100 || s.TrimStart != 0 {
		t.Fatal(s)
	}
	mp, e := v.OpenMP3(bytes.NewReader(taggedMP3("Xing", 73)))
	if e != nil {
		t.Fatal(e)
	}
	if mp.Info().TrimStart != int64(mp.Metadata().EncoderDelay) || mp.Info().TrimEnd != int64(mp.Metadata().EndPadding) {
		t.Fatal(mp.Info())
	}
}
func TestProbeHeaderOnly(t *testing.T) {
	// One Vorbis identification page, without comment, setup or audio packets.
	b := silentVorbis()[:28+30]
	m, err := v.Probe(bytes.NewReader(b), int64(len(b)))
	if err != nil || len(m.Tracks) != 1 || m.Tracks[0].Codec != v.CodecVorbis || m.Tracks[0].SampleRate != 44100 {
		t.Fatal(m, err)
	}
	if _, err = v.Open(bytes.NewBufferString("\x00\x00\x00\x18ftyp")); !errors.Is(err, v.ErrRandomAccess) {
		t.Fatal(err)
	}
	if _, err = v.Open(bytes.NewReader(b)); !errors.Is(err, v.ErrTruncated) {
		t.Fatal(err)
	}
}

func TestProbeLimit(t *testing.T) {
	data := waveFile(1, 16, nil)
	p := bytes.Index(data, []byte("fmt "))
	chunk := make([]byte, 8+(8<<20))
	copy(chunk, "JUNK")
	binary.LittleEndian.PutUint32(chunk[4:], 8<<20)
	data = append(data[:p:p], append(chunk, data[p:]...)...)
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	if _, e := v.Probe(bytes.NewReader(data), int64(len(data))); !errors.Is(e, v.ErrLimit) {
		t.Fatal(e)
	}
}
func TestWebMTrackSelection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracks.webm")
	matrixFF(t, "-f", "lavfi", "-i", "anullsrc=r=48000:cl=mono:d=1", "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo:d=1", "-map", "0:a", "-map", "1:a", "-c:a", "libopus", "-metadata:s:a:1", "language=jpn", "-disposition:a:0", "0", "-disposition:a:1", "default", path)
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	m, e := v.Probe(bytes.NewReader(b), int64(len(b)))
	if e != nil || len(m.Tracks) != 2 || m.Tracks[0].Default || !m.Tracks[1].Default || m.Tracks[1].Language != "jpn" || m.Tracks[1].Channels != 2 {
		t.Fatal(m, e)
	}
	d, e := v.Open(bytes.NewReader(b), v.WithTrack(1))
	if e != nil || d.Info().Channels != 2 {
		t.Fatal(e)
	}
	pcm, e := io.ReadAll(d)
	if e != nil || len(pcm) == 0 {
		t.Fatal(e)
	}
	if e = v.SeekFrame(d, 0); e != nil {
		t.Fatal(e)
	}
	again, e := io.ReadAll(d)
	if e != nil || !bytes.Equal(again, pcm) {
		t.Fatal(e, len(again), len(pcm))
	}
	if _, e = v.Open(bytes.NewReader(b), v.WithTrack(2)); !errors.Is(e, v.ErrTrackRange) {
		t.Fatal(e)
	}
	unsupported := bytes.Replace(b, []byte("A_OPUS"), []byte("A_NONE"), 1)
	m, e = v.Probe(bytes.NewReader(unsupported), int64(len(b)))
	if e != nil || len(m.Tracks) != 2 || m.Tracks[0].Supported || !m.Tracks[1].Supported {
		t.Fatal(m, e)
	}
	if _, e = v.Open(bytes.NewReader(unsupported), v.WithTrack(0)); !errors.Is(e, v.ErrUnsupported) {
		t.Fatal(e)
	}
}
