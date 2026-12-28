# DeepSeek ASR OpenAI Adapter

[English](CONFIG_en-US.md) · [简体中文](CONFIG_zh-CN.md) · [日本語](CONFIG_ja-JP.md) · **한국어** · [Русский](CONFIG_ru-RU.md)

[홈](README_ko-KR.md) · **설정과 API** · [작동 원리](DEVELOPMENT_ko-KR.md) · [변경 내역](CHANGELOG_ko-KR.md)

## HTTP API

`/health`를 제외한 모든 요청에 `Authorization: Bearer <키>`를 넣으세요. 앱에서 전사를 시험하려면 [앱 연결](README_ko-KR.md#앱-연결)을 참고하세요.

| 요청 | 용도 |
| --- | --- |
| `POST /v1/audio/transcriptions` | `multipart/form-data`로 `model=deepseek-asr`와 `file` 하나 전송 |
| `GET /v1/models` | 모델 목록 조회 |
| `GET /v1/key/check` | 오디오를 보내지 않고 DeepSeek에서 키와 잔액 확인 |
| `GET /health` | 키 없이 로컬 서비스 상태 확인 |

`response_format`의 기본값은 `json`입니다. 일반 텍스트만 받으려면 `text`로 지정하세요. 스트리밍, 타임스탬프, 자막은 지원하지 않습니다. DeepSeek이 언어를 자동으로 감지하며 어댑터는 `language`, `prompt`, `temperature`를 전달하지 않습니다.

## 인증

기본 모드인 `passthrough`에서는 설정 파일의 두 키를 비워 두세요. `fixed`에서는 서로 다른 두 키를 설정하고 앱에는 `adapter_key`만 전달하세요. 각 키는 공백 없는 인쇄 가능 ASCII 1~4096자입니다.

```yaml
auth:
  mode: fixed
  adapter_key: "REPLACE_WITH_RANDOM_LOCAL_TOKEN"
  deepseek_api_key: "REPLACE_WITH_DEEPSEEK_KEY"
  check_on_start: true
```

## 설정 파일 바꾸기

`--config`가 없으면 실행 파일 폴더와 작업 폴더 순으로 `config.yaml`을 찾습니다. 상대 경로는 [설정 파일](../../config.example.yaml)이 있는 폴더를 기준으로 합니다. 한국어로 표시하려면 `language`를 `ko-KR`로 바꾸고 재시작하세요.

`#`으로 시작하는 줄은 아래 설정에 대한 설명입니다. 들여쓰기를 유지하고 콜론 오른쪽 값만 바꾸세요. 저장한 뒤 어댑터를 다시 시작하세요.

서비스를 중지한 뒤 `--check`로 설정, 포트, 디코더를 오프라인에서 점검하세요. `--check-key`는 온라인으로 키와 잔액을 확인합니다. Docker에서는 수정 후 `docker compose up -d --force-recreate`를 실행하세요. Linux에서 자동으로 시작하려면 [systemd 설정 예시](../../deploy/linux/deepseek-asr-openai-adapter.service)를 참고하세요.

### 화면과 파일

| 항목 | 기본값 | 범위와 용도 |
| --- | --- | --- |
| `language` | `en-US` | 표시 언어. `en-US`, `zh-CN`, `ja-JP`, `ko-KR`, `ru-RU` 중 하나 |
| `data_dir` | `data` | 로그와 통계를 저장할 폴더. 빈 경로는 허용하지 않음. 통계를 덮어쓰지 않도록 인스턴스마다 별도 폴더 사용. Docker 단일 인스턴스에서는 기본값 권장 |
| `temp_dir` | `""` | 업로드와 분할 파일을 둘 폴더. 빈 값이면 시스템 임시 폴더 사용 |
| `cleanup_stale_temp` | `true` | Windows와 Linux에서 시작하거나 `--check`를 실행할 때 잠금이 풀린 이전 어댑터 작업 폴더만 정리 |
| `log_to_file` | `true` | `data_dir/logs/`에 날짜별로 로그 저장 |
| `log_retention_days` | `7` | 오늘을 포함해 1~3650일. 시작할 때와 날짜가 바뀐 뒤 처음 기록할 때 만료된 로그 삭제 |

### 주소와 키

| 항목 | 기본값 | 범위와 용도 |
| --- | --- | --- |
| `listen` | `127.0.0.1:8000` | `호스트:포트` 형식, 포트 1~65535. 실행 옵션 `--listen`이 우선 |
| `auth.mode` | `passthrough` | 앱의 키를 전달하는 `passthrough` 또는 서버 키를 쓰는 `fixed` |
| `auth.adapter_key` | `""` | `fixed`에서 앱이 제시할 전용 키. `passthrough`에서는 비워 둠 |
| `auth.deepseek_api_key` | `""` | `fixed`에서 서버가 사용할 DeepSeek 키. `passthrough`에서는 비워 둠 |
| `auth.check_on_start` | `true` | `fixed`로 시작할 때 키와 잔액 확인. 실패해도 경고만 표시 |

### 로컬 오디오 입력

| 항목 | 기본값 | 범위와 용도 |
| --- | --- | --- |
| `ffmpeg_path` | `""` | 버전 번호가 아니라 FFmpeg 실행 파일 또는 해당 폴더의 경로를 입력하세요. 비워 두면 자동으로 찾습니다. |
| `audio_track_index` | `0` | 0~2147483647. 채널이 아닌 오디오 트랙 번호. 첫 트랙은 0, 두 번째부터 FFmpeg 필요 |
| `passthrough_ogg_opus` | `false` | 조건에 맞는 Ogg Opus를 태그까지 그대로 전송. 스테레오는 왼쪽 채널만 인식 |

원본 전송은 첫 트랙의 단일 스트림(1~2채널)이 한 구간에 들어갈 때만 가능합니다.

패키지에 포함된 FFmpeg Lite를 쓰려면 `ffmpeg_path`를 비워 두세요. 경로를 직접 지정하려면 아래 예시를 참고해 이 줄을 수정하세요. 줄 앞에 공백을 넣지 말고 Windows 경로는 작은따옴표로 감싸세요.

| 지정 방법 | 설정 예시(한 줄만 선택) |
| --- | --- |
| 자동 검색 | `ffmpeg_path: ""` |
| Windows 실행 파일 | `ffmpeg_path: 'D:\FFmpeg\bin\ffmpeg.exe'` |
| Windows 폴더 | `ffmpeg_path: 'D:\FFmpeg\bin'` |
| Linux 실행 파일 | `ffmpeg_path: '/usr/bin/ffmpeg'` |

지정한 위치, 어댑터 폴더, `PATH` 순으로 찾습니다. Windows에서는 각 폴더의 `ffmpeg.exe`를 먼저 확인한 뒤 `ffmpeg-lite.exe`를 찾습니다.

### DeepSeek에 보낼 오디오

| 항목 | 기본값 | 범위와 용도 |
| --- | --- | --- |
| `upstream_audio_format` | `wav` | 모노 PCM16 `wav` 또는 손실 압축 `ogg_opus`. 후자는 `libopus` 지원 FFmpeg 필요 |
| `wav_sample_rate_hz` | `16000` | WAV 출력 주파수. 8000, 16000, 22050, 24000, 32000, 44100, 48000 Hz |
| `opus_bitrate_kbps` | `32` | Opus 전송률 1~256 kbps. 가변 모드에서는 목표값 |
| `opus_vbr` | `false` | Opus 전송률. `false`는 고정(CBR), `true`는 가변(VBR) |

### 녹음 길이와 분할

| 항목 | 기본값 | 범위와 용도 |
| --- | --- | --- |
| `max_upload_mb` | `200` | 변환 전 원본 파일 하나의 크기 상한. 1 MiB 이상 |
| `max_duration_seconds` | `3600` | 녹음 전체 길이 상한. 1초 이상, 기본 1시간 |
| `chunk_seconds` | `120` | 구간당 1~120초. 8 MiB에 먼저 도달하면 더 짧게 분할 |
| `silence_search_start_seconds` | `20` | 0~120초. 구간 상한에서 이만큼 앞선 지점부터 조용한 구간 탐색 |
| `silence_search_end_seconds` | `5` | 0~120초. 구간 상한에서 이만큼 앞선 지점에서 탐색 종료 |
| `preprocess_timeout_seconds` | `180` | 디코딩, 분할, 인코딩에 쓸 시간. 1~86400초, 전체 처리 시간 이내 |
| `processing_timeout_seconds` | `1200` | 업로드가 끝난 뒤 준비, 인식, 재시도까지 포함한 전체 제한 시간. 1~86400초 |

탐색 시작 값은 종료 값보다 커야 합니다. 둘 다 `0`이거나 시작 값이 실제 구간 길이 상한 이상이면 조용한 부분을 찾지 않고 상한에서 자릅니다. 예를 들어 `chunk_seconds`만 `6`으로 바꾸면 60초 녹음을 10개 구간으로 나눕니다.

### 동시 처리와 재시도

| 항목 | 기본값 | 범위와 용도 |
| --- | --- | --- |
| `max_concurrent_requests` | `2` | 1 이상. 전사와 `GET /v1/key/check`가 공유하는 로컬 동시 처리 건수 |
| `max_queued_requests` | `8` | 0 이상. 대기할 수 있는 전사 요청 수. `0`이면 자리가 없을 때 즉시 429 반환 |
| `queue_timeout_seconds` | `30` | 요청 본문을 읽기 전 최대 대기 시간. 1~1200초 |
| `max_parallel_chunks` | `5` | 인스턴스당 동시 ASR 요청 1~50건. 같은 DeepSeek 계정의 모든 앱이 50건을 공유 |
| `upstream_timeout_seconds` | `120` | 구간별 시도 한 번에 1~1200초. 업로드부터 응답 읽기까지 포함하며 업로드 자체는 최대 10분 |
| `max_retries` | `2` | 0 이상. DeepSeek에서 429 또는 503을 받은 구간만 재시도. `0`이면 재시도 안 함 |

### 로그, 사용량 및 요금

| 항목 | 기본값 | 범위와 용도 |
| --- | --- | --- |
| `log_requests` | `true` | 사용량을 집계하고 요청별로 파일 형식과 크기, 전처리 및 인식 시간을 기록. `log_to_file`을 켜면 일별 로그에도 저장 |
| `show_transcription` | `false` | 최종 전사 내용을 콘솔에 표시 |
| `log_transcription` | `false` | 최종 전사 내용을 일별 로그에 저장. `log_to_file: true` 필요 |
| `persist_stats` | `true` | `log_requests`가 켜져 있을 때 누적 통계를 `data_dir/stats.json`에 저장. `version`은 마지막으로 파일을 저장한 어댑터 버전이며 `vX.Y.Z` 형식의 문자열만 허용 |
| `price_cny_per_hour` | `0.39` | 0 이상의 유한한 수. 오디오 한 시간당 예상 단가(위안). 실제 청구액에는 영향 없음 |

두 출력 설정은 기본적으로 꺼져 있고 `log_requests`와 별도로 동작하며 클라이언트가 받는 응답에는 영향을 주지 않습니다. 콘솔 표시만 켜도 Docker나 systemd가 콘솔 출력을 저장할 수 있습니다.
