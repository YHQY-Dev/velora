# Third-party notices and distribution

Velora's own code is [Apache-2.0](LICENSE). Retain the notices and licenses for the components you distribute.

- [Broadcast decoders](internal/broadcast/LICENSE) adapt the MIT-licensed [BeatGlow/audio v1.3.5](https://github.com/BeatGlow/audio/tree/v1.3.5) bit reader, Dolby and WMA decoders and ASF packet reader. Velora supplies Go 1.20 adaptations, local transforms, checksums, error handling, WMA priming and stream integration.
- [TAK](internal/tak/NOTICE) is covered by [MPL-2.0](internal/tak/LICENSE). When distributing binaries containing it, provide the corresponding covered source, including modifications, and tell recipients how to obtain that exact version.
- [Musepack notices](internal/musepack/NOTICE) · [Opus license](internal/opus/COPYING) · [HE-AAC provenance and licenses](internal/aac/he/PROVENANCE.md)
