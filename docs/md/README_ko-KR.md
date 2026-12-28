# DeepSeek ASR OpenAI Adapter

[![Version v0.1.0](https://img.shields.io/badge/version-v0.1.0-2563eb)](CHANGELOG_ko-KR.md)
[![Go 1.23+](https://img.shields.io/badge/Go-1.23%2B-00ADD8?logo=go&logoColor=white)](../../go.mod)
[![Windows, Linux, Docker](https://img.shields.io/badge/platform-Windows%20%7C%20Linux%20%7C%20Docker-475569)](https://github.com/SmallM1NG/DeepSeek-ASR-OpenAI-Adapter/releases)
[![Languages: EN, ZH, JA, KO, RU](https://img.shields.io/badge/languages-EN%20%7C%20ZH%20%7C%20JA%20%7C%20KO%20%7C%20RU-0f766e)](CONFIG_ko-KR.md)
[![GitHub Stars](https://img.shields.io/github/stars/SmallM1NG/DeepSeek-ASR-OpenAI-Adapter?style=flat&logo=github&label=Stars&color=eab308)](https://github.com/SmallM1NG/DeepSeek-ASR-OpenAI-Adapter/stargazers)

[English](../../README.md) · [简体中文](README_zh-CN.md) · [日本語](README_ja-JP.md) · **한국어** · [Русский](README_ru-RU.md)

**홈** · [설정과 API](CONFIG_ko-KR.md) · [작동 원리](DEVELOPMENT_ko-KR.md) · [변경 내역](CHANGELOG_ko-KR.md)

OpenAI Audio Transcriptions API를 지원하는 앱에서 [DeepSeek ASR](https://api-docs.deepseek.com/guides/asr/)을 사용할 수 있습니다. 어댑터가 로컬에서 오디오를 변환하고 긴 녹음을 나눈 뒤 DeepSeek 클라우드로 보냅니다. 전사 결과는 녹음 순서대로 합쳐서 반환합니다.

![어댑터 콘솔](../imgs/preview.png)

## 설치

[Release](https://github.com/SmallM1NG/DeepSeek-ASR-OpenAI-Adapter/releases/latest)

| 다운로드 | 플랫폼 | 구성 |
| --- | --- | --- |
| `windows-amd64-with-ffmpeg-lite.zip` | [Windows AMD64](#windows) | 일반판에 FFmpeg Lite 포함 |
| `windows-amd64.zip` | [Windows AMD64](#windows) | 일반판, FFmpeg 미포함 |
| `windows-arm64.zip` | [Windows ARM64](#windows) | 일반판, FFmpeg 미포함 |
| `linux-amd64.zip` | [Linux AMD64](#linux) | systemd 서비스 파일 포함, FFmpeg 미포함 |
| `linux-arm64.zip` | [Linux ARM64](#linux) | systemd 서비스 파일 포함, FFmpeg 미포함 |
| `docker.zip` | [Docker](#docker) (AMD64 / ARM64) | Compose 설정 포함, 이미지 빌드 시 FFmpeg 선택 가능 |

[FFmpeg Lite](../../ci/ffmpeg/build.sh)는 FFmpeg 9.1에서 음성 전사에 필요한 오디오 처리 기능만 남겨 이 프로젝트용으로 직접 빌드한 경량 버전입니다.

## 실행

쓰기 권한이 있는 폴더에 패키지의 압축을 풉니다. 시작 로그에 `[READY]`가 표시되면 [앱을 연결](#앱-연결)할 수 있습니다.

### Windows

`deepseek-asr-openai-adapter.exe`를 두 번 클릭합니다.

### Linux

Debian과 Ubuntu에서는 `sudo apt install ca-certificates ffmpeg`로 필요한 패키지를 설치할 수 있습니다.

```sh
chmod +x deepseek-asr-openai-adapter
./deepseek-asr-openai-adapter
```

### Docker

Docker Compose v2를 사용합니다. 컨테이너 사용자(UID 10001)에게 `config.yaml` 읽기 권한이 필요합니다.

```sh
docker compose build --build-arg WITH_FFMPEG=true adapter
docker compose up -d --no-build
```

`WITH_FFMPEG`를 `false`로 설정하면 FFmpeg 없이 빌드합니다. 로그는 `docker compose logs -f adapter`로 확인할 수 있습니다.

### 소스에서 실행하기

Go 1.23 이상으로 프로젝트 루트에서 `go run . --config config.yaml`을 실행하거나 `go build .`으로 빌드하세요. FFmpeg는 따로 설치하세요.

Docker로 빌드할 때 루트에 `config.yaml`이 없다면 [설정 예시](../../config.example.yaml)를 복사해 만드세요. `deploy/docker`에서 위의 [Docker 명령](#docker)을 실행하세요.

## 앱 연결

같은 컴퓨터의 앱에서 OpenAI 음성 전사를 선택하세요.

| 앱 설정 | 입력할 값 |
| --- | --- |
| Base URL | `http://127.0.0.1:8000/v1` |
| 전체 전사 URL(필요한 경우) | `http://127.0.0.1:8000/v1/audio/transcriptions` |
| Model | `deepseek-asr` |
| API Key(`passthrough`, 기본값) | 본인의 [DeepSeek API 키](https://platform.deepseek.com/api_keys) |
| API Key([`fixed`](CONFIG_ko-KR.md#인증)) | 서버에 설정한 `auth.adapter_key` 값 |

설정을 저장한 뒤 앱에서 한 문장을 녹음하고 전사 결과가 돌아오는지 확인하세요.

연결에 실패하면 [서비스 상태](http://127.0.0.1:8000/health)를 확인하세요. `{"status":"ok"}`는 서비스가 실행 중이라는 뜻이며 키의 유효성은 확인하지 않습니다.

종료하려면 `Ctrl+C`를 누르세요. Docker에서는 `docker compose down`으로 데이터 볼륨을 유지한 채 서비스를 종료합니다.

[GPL-3.0-only](../../LICENSE) · [제3자 라이선스 및 저작권 고지](../../THIRD-PARTY-LICENSES.txt)
