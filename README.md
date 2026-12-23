# Velora

[简体中文](README.zh-CN.md)

Velora is a Go audio decoding library in early development. Its goal is to read audio from files and streams and deliver PCM to applications without requiring CGO or an audio device.

`velora.Open(src)` detects RIFF/WAVE and native FLAC by signature. No file extension or seeking is required. Use `OpenWAVE` or `OpenFLAC` when the format is known.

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

PCM is interleaved at the original rate, channel count and bit depth. Eight-bit samples are unsigned; 16-, 24- and 32-bit samples are signed little-endian integers. The caller owns the input stream.

- **WAVE**: reads the first integer PCM data chunk, skipping unknown chunks and padding. Float and extensible WAVE are not supported.
- **FLAC**: [RFC 9639](https://www.rfc-editor.org/rfc/rfc9639), 1–8 channels, constant, verbatim, fixed and LPC subframes. Checks CRC-8 and CRC-16 before releasing each frame, not the whole-stream MD5.
- MP3, Ogg FLAC, mid-stream format changes and seeking are not supported yet.

## Development

Use Go 1.20 or newer. From the repository root:

```sh
go test ./...
go vet ./...
```

See [Design and development rules](docs/design.md) for module boundaries, sample conventions and how to test a new decoder.
