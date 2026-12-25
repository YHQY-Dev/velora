# Velora

[English](README.md)

Velora 是纯 Go 音频解码库，将文件或流解码为交错整数或 float32 PCM。需要 Go 1.20+，不依赖 CGO、音频设备或外部解码器。

支持 WAV、FLAC、MP3、AAC、ALAC、Vorbis、Opus、WavPack 等格式。实验性支持部分 AC-3、E-AC-3、ASF/WMA 和 Matroska 音频。具体编码配置和限制见[格式参考](docs/formats.md)。

[v2.2.0 更新说明](docs/release/v2.2.0.md)：新增 G.711 和 WAVE ADPCM 解码、可复用的 Ogg Opus 索引、CUE 分轨读取、封面按需读取及解码错误诊断。

## 快速使用

```sh
go get github.com/YHQY-Dev/velora/v2@v2.2.0
```

导入 `io` 和 `github.com/YHQY-Dev/velora/v2`：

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

`d.Format()` 描述输出字节格式，`d.Info()` 提供采样率、声道布局和有效帧数。需要浮点采样时使用 `OpenFloat32`。输入由调用方关闭。

[API](docs/api.md) · [项目边界](docs/architecture.md) · [版本记录](docs/release/) · [许可证与分发](THIRD_PARTY_NOTICES.md)
