# DeepSeek ASR OpenAI Adapter

[![Version v0.1.0](https://img.shields.io/badge/version-v0.1.0-2563eb)](CHANGELOG_ru-RU.md)
[![Go 1.23+](https://img.shields.io/badge/Go-1.23%2B-00ADD8?logo=go&logoColor=white)](../../go.mod)
[![Windows, Linux, Docker](https://img.shields.io/badge/platform-Windows%20%7C%20Linux%20%7C%20Docker-475569)](https://github.com/SmallM1NG/DeepSeek-ASR-OpenAI-Adapter/releases)
[![Languages: EN, ZH, JA, KO, RU](https://img.shields.io/badge/languages-EN%20%7C%20ZH%20%7C%20JA%20%7C%20KO%20%7C%20RU-0f766e)](CONFIG_ru-RU.md)
[![GitHub Stars](https://img.shields.io/github/stars/SmallM1NG/DeepSeek-ASR-OpenAI-Adapter?style=flat&logo=github&label=Stars&color=eab308)](https://github.com/SmallM1NG/DeepSeek-ASR-OpenAI-Adapter/stargazers)

[English](../../README.md) · [简体中文](README_zh-CN.md) · [日本語](README_ja-JP.md) · [한국어](README_ko-KR.md) · **Русский**

**Главная** · [Настройки и API](CONFIG_ru-RU.md) · [Как это работает](DEVELOPMENT_ru-RU.md) · [История изменений](CHANGELOG_ru-RU.md)

Используйте [DeepSeek ASR](https://api-docs.deepseek.com/guides/asr/) в приложениях с поддержкой OpenAI Audio Transcriptions API. Адаптер преобразует аудио и делит длинные записи на фрагменты локально, отправляет их в DeepSeek для распознавания и собирает текст в порядке записи.

![Консоль адаптера](../imgs/preview.png)

## Установка

[Release](https://github.com/SmallM1NG/DeepSeek-ASR-OpenAI-Adapter/releases/latest)

| Скачать | Платформа | Состав |
| --- | --- | --- |
| `windows-amd64-with-ffmpeg-lite.zip` | [Windows AMD64](#windows) | Стандартный адаптер с FFmpeg Lite |
| `windows-amd64.zip` | [Windows AMD64](#windows) | Стандартный адаптер без FFmpeg |
| `windows-arm64.zip` | [Windows ARM64](#windows) | Стандартный адаптер без FFmpeg |
| `linux-amd64.zip` | [Linux AMD64](#linux) | С файлом службы systemd, без FFmpeg |
| `linux-arm64.zip` | [Linux ARM64](#linux) | С файлом службы systemd, без FFmpeg |
| `docker.zip` | [Docker](#docker) (AMD64 / ARM64) | Конфигурация Compose, FFmpeg можно добавить при сборке образа |

Мы собрали [FFmpeg Lite](../../ci/ffmpeg/build.sh) на основе FFmpeg 9.1 специально для этого проекта, оставив только функции обработки звука, нужные для распознавания речи.

## Запуск

Распакуйте архив в папку с правом записи. Когда в журнале появится `[READY]`, можно [подключить приложение](#подключение-приложения).

### Windows

Запустите `deepseek-asr-openai-adapter.exe` двойным щелчком.

### Linux

В Debian и Ubuntu зависимости можно установить командой `sudo apt install ca-certificates ffmpeg`.

```sh
chmod +x deepseek-asr-openai-adapter
./deepseek-asr-openai-adapter
```

### Docker

Используйте Docker Compose v2. Пользователю контейнера (UID 10001) нужен доступ на чтение `config.yaml`.

```sh
docker compose build --build-arg WITH_FFMPEG=true adapter
docker compose up -d --no-build
```

Для сборки без FFmpeg задайте `WITH_FFMPEG=false`. Журнал можно просмотреть командой `docker compose logs -f adapter`.

### Запуск из исходного кода

В корне проекта выполните `go run . --config config.yaml` или соберите программу командой `go build .`. Нужен Go 1.23 или новее. FFmpeg установите отдельно.

Для сборки в Docker создайте `config.yaml` из [шаблона](../../config.example.yaml), если этого файла нет в корне проекта. Выполните [команды из раздела Docker](#docker) в папке `deploy/docker`.

## Подключение приложения

В приложении на том же компьютере выберите распознавание речи через OpenAI.

| Поле | Значение |
| --- | --- |
| Base URL | `http://127.0.0.1:8000/v1` |
| Полный URL для распознавания (если нужен) | `http://127.0.0.1:8000/v1/audio/transcriptions` |
| Model | `deepseek-asr` |
| API Key (`passthrough`, по умолчанию) | Ваш [ключ API DeepSeek](https://platform.deepseek.com/api_keys) |
| API Key ([`fixed`](CONFIG_ru-RU.md#где-хранить-ключ)) | Значение `auth.adapter_key` из настроек сервера |

Сохраните настройки, запишите короткую фразу и проверьте, что приложение получило её текст.

Если подключиться не удаётся, проверьте [состояние службы](http://127.0.0.1:8000/health). Ответ `{"status":"ok"}` подтверждает работу адаптера, но не проверяет ключ.

Для остановки нажмите `Ctrl+C`. В Docker выполните `docker compose down`, чтобы остановить службу и сохранить том данных.

[GPL-3.0-only](../../LICENSE) · [Лицензии и уведомления сторонних компонентов](../../THIRD-PARTY-LICENSES.txt)
