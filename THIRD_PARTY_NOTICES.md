# Third-party notices and distribution

Velora's own code is [Apache-2.0](LICENSE). Retain the notices and licenses for the components you distribute.

- [Broadcast decoders](internal/broadcast/LICENSE) adapt the MIT-licensed [BeatGlow/audio v1.3.5](https://github.com/BeatGlow/audio/tree/v1.3.5) bit reader, Dolby and WMA decoders and ASF packet reader. Velora supplies Go 1.20 adaptations, local transforms, checksums, error handling, WMA priming and stream integration. The WMA transform uses Velora's shared MDCT. For AC-3 interoperability, the zero-seed sequence in [noise.go](internal/broadcast/dolby/noise.go) was generated from the initialization procedure documented there; see FFmpeg n7.1 [generator](https://github.com/FFmpeg/FFmpeg/blob/n7.1/libavutil/lfg.c) and [decoder](https://github.com/FFmpeg/FFmpeg/blob/n7.1/libavcodec/ac3dec.c) for reference.
- [TAK](internal/tak/NOTICE) is covered by [MPL-2.0](internal/tak/LICENSE). When distributing binaries containing it, provide the corresponding covered source, including modifications, and tell recipients how to obtain that exact version.
- The SIMD dispatch uses [golang.org/x/sys](https://github.com/golang/sys/blob/v0.20.0/LICENSE) (BSD-3-Clause). Include its license in binary distributions containing it.
- [Musepack notices](internal/musepack/NOTICE) · [Opus license](internal/opus/COPYING) · [HE-AAC provenance and licenses](internal/aac/he/PROVENANCE.md)
