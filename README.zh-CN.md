# Velora

[English](README.md)

Velora 是一个开发中的 Go 音频解码库。目标是从文件或网络流读取音频，向应用程序提供 PCM 数据，不依赖 CGO 或音频设备。

**当前阶段：项目初始化，尚不支持音频解码。** 首个里程碑是从 RIFF/WAVE 文件中流式读取整数 PCM，之后分别实现 FLAC 和 MP3。

## 本地开发

使用 Go 1.20 或更高版本，在仓库根目录运行：

```sh
go test ./...
go vet ./...
```

模块边界、采样约定和解码器测试要求见[设计与开发规范](docs/design.md)。
