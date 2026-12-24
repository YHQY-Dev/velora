package tests

import (
	"bytes"
	"encoding/binary"
	"github.com/YHQY-Dev/velora/v2"
	"io"
	"math/bits"
	"math/rand"
	"testing"
)

const dsdFrames = 8195

func dsdFixtures() [][]byte {
	const frames = dsdFrames
	raw := make([]byte, frames*2)
	rand.New(rand.NewSource(88)).Read(raw)
	dsf := make([]byte, 92+6*4096)
	copy(dsf, "DSD ")
	le := binary.LittleEndian
	le.PutUint64(dsf[4:], 28)
	le.PutUint64(dsf[12:], uint64(len(dsf)))
	copy(dsf[28:], "fmt ")
	le.PutUint64(dsf[32:], 52)
	le.PutUint32(dsf[40:], 1)
	le.PutUint32(dsf[48:], 2)
	le.PutUint32(dsf[52:], 2)
	le.PutUint32(dsf[56:], 2822400)
	le.PutUint32(dsf[60:], 1)
	le.PutUint64(dsf[64:], frames*8)
	le.PutUint32(dsf[72:], 4096)
	copy(dsf[80:], "data")
	le.PutUint64(dsf[84:], uint64(len(dsf)-80))
	for i, v := range raw {
		dsf[92+i/8192*8192+i%2*4096+i/2%4096] = bits.Reverse8(v)
	}
	chunk := func(id string, p []byte) []byte {
		b := make([]byte, 12)
		copy(b, id)
		binary.BigEndian.PutUint64(b[4:], uint64(len(p)))
		return append(b, p...)
	}
	rate := make([]byte, 4)
	binary.BigEndian.PutUint32(rate, 2822400)
	prop := append([]byte("SND "), chunk("FS  ", rate)...)
	prop = append(prop, chunk("CHNL", []byte("\x00\x02SLFTSRGT"))...)
	prop = append(prop, chunk("CMPR", []byte("DSD \x01x"))...)
	body := append([]byte("DSD "), chunk("PROP", prop)...)
	dff := chunk("FRM8", append(body, chunk("DSD ", raw)...))
	return [][]byte{dsf, dff}
}
func TestDSDHeaderOnly(t *testing.T) {
	for i, p := range dsdFixtures() {
		end := []int{92, len(p) - dsdFrames*2}[i]
		d, err := velora.OpenDSD(bytes.NewReader(p[:end]), int64(len(p)))
		if err != nil {
			t.Fatal(i, err)
		}
		if _, err = d.Read(make([]byte, 6)); err == nil {
			t.Fatal("missing payload")
		}
	}
}
func TestDSD(t *testing.T) {
	const frames = dsdFrames
	var ref []byte
	for _, p := range dsdFixtures() {
		checkProfile(t, p, velora.CodecDSD)
		d := matrixOpen(t, p)
		pcm, e := io.ReadAll(d)
		if e != nil || len(pcm) != frames*6 || d.Format().SampleRate != 352800 || ref != nil && !bytes.Equal(pcm, ref) {
			t.Fatal(len(pcm), e)
		}
		randomSeeks(t, p, pcm)
		ref = pcm
		for _, n := range []int64{4095, 8194, 0, 4096, frames} {
			if e := velora.SeekFrame(d, n); e != nil {
				t.Fatal(e)
			}
			tail, e := io.ReadAll(d)
			if e != nil || !bytes.Equal(tail, pcm[n*6:]) {
				t.Fatal(n, e)
			}
		}
		if _, e := velora.OpenDSD(bytes.NewReader(p), int64(len(p)-1)); e == nil {
			t.Fatal("accepted truncated payload")
		}
	}
}
