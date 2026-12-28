# DeepSeek ASR OpenAI Adapter

[![Version v0.1.0](https://img.shields.io/badge/version-v0.1.0-2563eb)](CHANGELOG_zh-CN.md)
[![Go 1.23+](https://img.shields.io/badge/Go-1.23%2B-00ADD8?logo=go&logoColor=white)](../../go.mod)
[![Windows, Linux, Docker](https://img.shields.io/badge/platform-Windows%20%7C%20Linux%20%7C%20Docker-475569)](https://github.com/SmallM1NG/DeepSeek-ASR-OpenAI-Adapter/releases)
[![Languages: EN, ZH, JA, KO, RU](https://img.shields.io/badge/languages-EN%20%7C%20ZH%20%7C%20JA%20%7C%20KO%20%7C%20RU-0f766e)](CONFIG_zh-CN.md)
[![GitHub Stars](https://img.shields.io/github/stars/SmallM1NG/DeepSeek-ASR-OpenAI-Adapter?style=flat&logo=github&label=Stars&color=eab308)](https://github.com/SmallM1NG/DeepSeek-ASR-OpenAI-Adapter/stargazers)

[English](../../README.md) · **简体中文** · [日本語](README_ja-JP.md) · [한국어](README_ko-KR.md) · [Русский](README_ru-RU.md)

**首页** · [配置与接口](CONFIG_zh-CN.md) · [工作原理](DEVELOPMENT_zh-CN.md) · [更新日志](CHANGELOG_zh-CN.md)

在支持 OpenAI Audio Transcriptions API 的客户端里使用 [DeepSeek ASR](https://api-docs.deepseek.com/zh-cn/guides/asr/)。适配器在本地转换音频、切分长录音，交给 DeepSeek 云端识别，再按原顺序合并文本。

![适配器控制台](../imgs/preview.png)

## 安装

[Release](https://github.com/SmallM1NG/DeepSeek-ASR-OpenAI-Adapter/releases/latest)

| 下载 | 平台 | 说明 |
| --- | --- | --- |
| `windows-amd64-with-ffmpeg-lite.zip` | [Windows AMD64](#windows) | 标准版适配器 + FFmpeg Lite |
| `windows-amd64.zip` | [Windows AMD64](#windows) | 标准版，不含 FFmpeg |
| `windows-arm64.zip` | [Windows ARM64](#windows) | 标准版，不含 FFmpeg |
| `linux-amd64.zip` | [Linux AMD64](#linux) | 附 systemd 服务文件，不含 FFmpeg |
| `linux-arm64.zip` | [Linux ARM64](#linux) | 附 systemd 服务文件，不含 FFmpeg |
| `docker.zip` | [Docker](#docker)（AMD64 / ARM64） | 含 Compose 配置，构建镜像时可选装 FFmpeg |

[FFmpeg Lite](../../ci/ffmpeg/build.sh) 是我们基于 FFmpeg 9.1 专为本项目裁剪并编译的轻量版，只保留语音转写所需的音频处理功能。

## 启动

将发行包解压到可写目录。启动日志中出现 `[READY]` 后即可[连接客户端](#连接客户端)。

### Windows

双击 `deepseek-asr-openai-adapter.exe` 启动。

### Linux

Debian / Ubuntu 可用 `sudo apt install ca-certificates ffmpeg` 安装依赖。

```sh
chmod +x deepseek-asr-openai-adapter
./deepseek-asr-openai-adapter
```

### Docker

使用 Docker Compose v2。容器用户（UID 10001）需要 `config.yaml` 的读取权限。

```sh
docker compose build --build-arg WITH_FFMPEG=true adapter
docker compose up -d --no-build
```

将 `WITH_FFMPEG` 设为 `false` 可构建不含 FFmpeg 的镜像。查看日志：`docker compose logs -f adapter`。

### 从源码启动

使用 Go 1.23+，在项目根目录运行 `go run . --config config.yaml`，或用 `go build .` 编译。FFmpeg 需自备。

用 Docker 构建时，若根目录没有 `config.yaml`，先将[配置模板](../../config.example.yaml)复制为 `config.yaml`，再进入 `deploy/docker` 执行上面的 [Docker 命令](#docker)。

## 连接客户端

在本机客户端选择 OpenAI 语音转写。

| 设置 | 填写内容 |
| --- | --- |
| Base URL | `http://127.0.0.1:8000/v1` |
| 完整转写地址（按需） | `http://127.0.0.1:8000/v1/audio/transcriptions` |
| Model | `deepseek-asr` |
| API Key（`passthrough`，默认） | 你的 [DeepSeek API 密钥](https://platform.deepseek.com/api_keys) |
| API Key（[`fixed`](CONFIG_zh-CN.md#监听与密钥)） | 服务端配置的 `auth.adapter_key` 值 |

保存设置后，在客户端录一句话，确认能收到转写结果。

连接失败时可查看[服务状态](http://127.0.0.1:8000/health)。`{"status":"ok"}` 仅表示服务在线，不验证密钥。

按 `Ctrl+C` 停止服务。Docker 用 `docker compose down`，保留数据卷。

[GPL-3.0-only](../../LICENSE) · [第三方许可与声明](../../THIRD-PARTY-LICENSES.txt)
