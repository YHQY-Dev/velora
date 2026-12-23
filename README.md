# Velora

[简体中文](README.zh-CN.md)

Velora is a Go audio decoding library in early development. Its goal is to read audio from files and streams and deliver PCM to applications without requiring CGO or an audio device.

`velora.Open(src)` detects RIFF/WAVE, native FLAC and MP3 by signature. No file extension or seeking is required. Use `OpenWAVE`, `OpenFLAC` or `OpenMP3` when the format is known.

```go
// src is an io.Reader; dst is an io.Writer that accepts raw PCM.
d, err := velora.Open(src)
if err != nil {
    return err
}
fmt.Println(d.Format())
_, err = io.Copy(dst, d)
return err
```

PCM is interleaved at the original rate and channel count. WAVE and FLAC retain their bit depth. Eight-bit samples are unsigned; 16-, 24- and 32-bit samples are signed little-endian integers. The caller owns the input stream.

- **WAVE**: reads the first integer PCM data chunk, skipping unknown chunks and padding. Float and extensible WAVE are not supported.
- **FLAC**: [RFC 9639](https://www.rfc-editor.org/rfc/rfc9639), 1–8 channels, constant, verbatim, fixed and LPC subframes. Checks CRC-8 and CRC-16 before releasing each frame. For a separate full-stream MD5 check, call `velora.VerifyFLAC(src)` from the beginning. A missing checksum returns `ErrNoFLACDigest`.
- **MP3 (experimental)**: MPEG-1/2/2.5 Layer III at nine rates from 8 to 48 kHz, mono, stereo, mid/side and intensity stereo, CBR or VBR, S16LE output. Call `Metadata()` on the decoder returned by `OpenMP3` for Xing, Info or VBRI frame and byte counts. Valid LAME or compatible tags enable gapless trimming. No free format or CRC verification.
- Ogg FLAC and mid-stream format changes are not supported.

For WAVE, FLAC and MP3 on seekable input, use `s, ok := d.(velora.SeekableDecoder)` and check `ok` before calling `s.SeekFrame(n)`. The absolute position counts sample frames, not bytes: `int64(d.Format().SampleRate)` is one second. WAVE seeks directly; FLAC and MP3 build sparse indexes while decoding, so the first forward seek can require decoding all preceding frames. MP3 positions start at the first sample after trimming.

For floating-point audio, use `d, err := velora.OpenMP3Float32(src)`. Its `Read([]float32)` returns a count of interleaved samples, not bytes. Full scale is 1; peaks are not clipped. Check for `velora.SeekableFloatMP3` before seeking.

On an i5-14600K, decoding 30 seconds of synthetic MP3 to S16LE took **10.12 ms** for stereo CBR and **7.74 ms** for mono VBR. That is **1.49× and 1.29×** the throughput of `8b11b3d`, with 3 instead of 4 heap allocations per non-seekable stream. See [Go decoder comparisons, FFmpeg checks and known differences](benchmarks/mp3/README.md).

On three stereo files the optimized FLAC decoder ran **1.27–1.32×** as fast as `8b11b3d` on an i5-14600K. See [measurements and reproduction steps](benchmarks/flac/README.md) for Go peers and the separate FFmpeg CLI comparison.

## Development

Use Go 1.20 or newer. From the repository root:

```sh
go test ./...
go vet ./...
```

See [Design and development rules](docs/design.md) for module boundaries, sample conventions and how to test a new decoder.
