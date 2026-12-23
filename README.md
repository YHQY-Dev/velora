# Velora

[简体中文](README.zh-CN.md)

Velora is a Go audio decoding library in early development. Its goal is to read audio from files and streams and deliver PCM to applications without requiring CGO or an audio device.

**Status:** project foundation only. No audio formats are supported yet. The first milestone is streaming integer PCM from RIFF/WAVE files. FLAC and MP3 are planned separately.

## Development

Use Go 1.20 or newer. From the repository root:

```sh
go test ./...
go vet ./...
```

See [Design and development rules](docs/design.md) for module boundaries, sample conventions and how to test a new decoder.
