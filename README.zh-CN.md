# Velora

[English](README.md)

Velora 是一个开发中的 Go 音频解码库。目标是从文件或网络流读取音频，向应用程序提供 PCM 数据，不依赖 CGO 或音频设备。

`velora.Open(src)` 根据文件头识别 RIFF/WAVE、原生 FLAC 和 MP3，不需要文件扩展名或可跳转的输入源。也可以直接使用 `OpenWAVE`、`OpenFLAC` 或 `OpenMP3`。

```go
// src 为 io.Reader，dst 为接收原始 PCM 的 io.Writer。
d, err := velora.Open(src)
if err != nil {
    return err
}
fmt.Println(d.Format())
_, err = io.Copy(dst, d)
return err
```

输出保留采样率和声道数，按声道交错排列。WAVE 和 FLAC 还保留原始位深。8 位为无符号整数；16、24、32 位为小端有符号整数。输入源由调用者关闭。

- **WAVE**：读取首个整数 PCM 数据块，跳过未知块及填充。暂不支持浮点和扩展格式。
- **FLAC**：依据 [RFC 9639](https://www.rfc-editor.org/rfc/rfc9639) 实现，支持 1～8 声道、恒定值、原始采样、固定预测和 LPC。逐帧验证 CRC-8 和 CRC-16。如需额外校验整个音频流的 MD5，可从文件开头调用 `velora.VerifyFLAC(src)`；未提供摘要时返回 `ErrNoFLACDigest`。
- **MP3（实验性）**：支持 MPEG-1 Layer III，32、44.1 和 48 kHz，单声道、立体声及中侧立体声，CBR 和 VBR，输出 16 位有符号 PCM。暂不支持 MPEG-2/2.5、强度立体声、自由码率、CRC 校验、跳转和无缝播放裁剪。
- 暂不支持 Ogg FLAC 和流中格式切换。

WAVE 和 FLAC 输入可跳转时，先用 `s, ok := d.(velora.SeekableDecoder)` 判断能力，再调用 `s.SeekFrame(n)`。位置从 0 开始，单位是采样帧而不是字节。例如 `int64(d.Format().SampleRate)` 对应第 1 秒。WAVE 直接定位；FLAC 边解码边建立稀疏索引，首次向前跳转可能需要解码此前的所有帧。

在 i5-14600K 上测试三首立体声 FLAC，优化后解码速度为 `befd2d3` 的 **1.89～2.16 倍**。其他 Go 解码器对比、FFmpeg 命令行参考值和复现方法见[基准说明](benchmarks/flac/README.md)。

## 本地开发

使用 Go 1.20 或更高版本，在仓库根目录运行：

```sh
go test ./...
go vet ./...
```

模块边界、采样约定和解码器测试要求见[设计与开发规范](docs/design.md)。
