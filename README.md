# Velora

[简体中文](README.zh-CN.md)

Velora decodes audio files and streams to interleaved integer or float32 PCM in pure Go. It requires Go 1.20+ and no CGO, audio device or external decoder.

Inputs include WAV, FLAC, MP3, AAC, ALAC, Vorbis, Opus and WavPack. Experimental support covers selected AC-3, E-AC-3, ASF/WMA and Matroska streams. See [formats and limits](docs/formats.md) for supported profiles.

[What's new in v2.2.0](docs/release/v2.2.0.md): G.711 and WAVE ADPCM decoding, reusable Ogg Opus indexes, CUE track readers, on-demand cover art and decode diagnostics.

## Quick start

```sh
go get github.com/YHQY-Dev/velora/v2@v2.2.0
```

Import `io` and `github.com/YHQY-Dev/velora/v2`:

```go
func decode(src io.Reader, dst io.Writer) error {
    d, err := velora.Open(src)
    if err != nil {
        return err
    }
    _, err = io.Copy(dst, d)
    return err
}
```

`d.Format()` describes the output bytes. `d.Info()` reports the sample rate, channel layout and playable frame count. Use `OpenFloat32` for floating-point samples. The caller owns the input.

[API](docs/api.md) · [Scope](docs/architecture.md) · [Releases](docs/release/) · [Licensing and distribution](THIRD_PARTY_NOTICES.md)
