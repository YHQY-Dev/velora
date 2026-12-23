# Velora

[English](README.md)

Velora 是一个开发中的 Go 音频解码库。目标是从文件或网络流读取音频，向应用程序提供 PCM 数据，不依赖 CGO 或音频设备。

`velora.Open(src)` 根据文件头识别 RIFF/WAVE 和原生 FLAC，不需要文件扩展名或可跳转的输入源。也可以直接使用 `OpenWAVE` 或 `OpenFLAC`。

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

输出保留采样率、声道数和位深，按声道交错排列。8 位为无符号整数；16、24、32 位为小端有符号整数。输入源由调用者关闭。

- **WAVE**：读取首个整数 PCM 数据块，跳过未知块及填充。暂不支持浮点和扩展格式。
- **FLAC**：依据 [RFC 9639](https://www.rfc-editor.org/rfc/rfc9639) 实现，支持 1～8 声道、恒定值、原始采样、固定预测和 LPC。逐帧验证 CRC-8 和 CRC-16，暂不校验整个音频流的 MD5。
- 暂不支持 MP3、Ogg FLAC、流中格式切换和随机跳转。

## 本地开发

使用 Go 1.20 或更高版本，在仓库根目录运行：

```sh
go test ./...
go vet ./...
```

模块边界、采样约定和解码器测试要求见[设计与开发规范](docs/design.md)。
