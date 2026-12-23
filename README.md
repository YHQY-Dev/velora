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
- **MP3 (experimental)**: MPEG-1 Layer III at 32, 44.1 or 48 kHz, mono, stereo and mid/side, CBR or VBR, signed 16-bit output. No MPEG-2/2.5, intensity stereo, free format, CRC verification, seeking or gapless trimming.
- Ogg FLAC and mid-stream format changes are not supported.

For WAVE and FLAC on seekable input, use `s, ok := d.(velora.SeekableDecoder)` and check `ok` before calling `s.SeekFrame(n)`. The absolute position counts sample frames, not bytes: `int64(d.Format().SampleRate)` is one second. WAVE seeks directly; FLAC builds a sparse index as it decodes, so the first forward seek can require decoding all preceding frames.

On three stereo files the optimized FLAC decoder ran **1.89–2.16×** as fast as `befd2d3` on an i5-14600K. See [measurements and reproduction steps](benchmarks/flac/README.md) for Go peers and the separate FFmpeg CLI comparison.

## Development

Use Go 1.20 or newer. From the repository root:

```sh
go test ./...
go vet ./...
```

See [Design and development rules](docs/design.md) for module boundaries, sample conventions and how to test a new decoder.
