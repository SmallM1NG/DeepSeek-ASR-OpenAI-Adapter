package i18n

var (
	ConfigWAVRate = message(
		"Set wav_sample_rate_hz to one of these values: %s.", "wav_sample_rate_hz 只能填写以下采样率之一：%s。",
		"wav_sample_rate_hz には次のいずれかを指定してください：%s。", "wav_sample_rate_hz에 다음 중 하나를 지정하세요: %s.",
		"Выберите для wav_sample_rate_hz одно из значений: %s.",
	)
	ConfigAudioFormat = message(
		"Set upstream_audio_format to wav or ogg_opus.", "upstream_audio_format 只允许 wav 或 ogg_opus。",
		"upstream_audio_format には wav または ogg_opus を指定してください。", "upstream_audio_format은 wav 또는 ogg_opus로 설정하세요.",
		"Укажите для upstream_audio_format значение wav или ogg_opus.",
	)
	LogEncoding       = message("Send as", "上游编码", "送信形式", "전송 형식", "Отправка")
	OpusDirect        = message("Ogg Opus unchanged", "Ogg Opus 原文件直传", "Ogg Opus をそのまま送信", "Ogg Opus 원본 전송", "Ogg Opus без изменений")
	OpusDirectEnabled = message("Pass through eligible Ogg Opus files", "符合条件的 Ogg Opus 直接上传", "対応する Ogg Opus は変換せずに送信", "조건을 충족하는 Ogg Opus는 원본 전송", "Подходящие Ogg Opus передаются без изменений")
	TrackNeedsFFmpeg  = message(
		"A nonzero audio_track_index requires FFmpeg.", "audio_track_index 不为 0 时需要 FFmpeg。",
		"audio_track_index が 0 以外の場合は FFmpeg が必要です。", "audio_track_index가 0이 아니면 FFmpeg가 필요합니다.",
		"При audio_track_index, отличном от 0, требуется FFmpeg.",
	)
	FFmpegDirectOnly = message(
		"%v  ·  Only mono %d Hz PCM16 WAV and eligible Ogg Opus files are supported.",
		"%v  ·  仅支持 %d Hz 单声道 PCM16 WAV 和可直传的 Ogg Opus。",
		"%v  ·  %d Hz モノラル PCM16 WAV と直接送信できる Ogg Opus のみ処理できます。",
		"%v  ·  %d Hz 모노 PCM16 WAV 및 원본 전송이 가능한 Ogg Opus만 지원됩니다.",
		"%v  ·  Только монофонический PCM16 WAV (%d Гц) и подходящие Ogg Opus.",
	)
	OpusUnavailable = message(
		"Ogg Opus test failed. Use FFmpeg with libopus or set upstream_audio_format: wav.",
		"Ogg Opus 编码测试失败。请使用支持 libopus 的 FFmpeg，或设置 upstream_audio_format: wav。",
		"Ogg Opus のテストに失敗しました。libopus 対応の FFmpeg を使うか、upstream_audio_format: wav に設定してください。",
		"Ogg Opus 테스트 실패. libopus를 지원하는 FFmpeg를 사용하거나 upstream_audio_format: wav로 설정하세요.",
		"Проверка Ogg Opus не пройдена. Используйте FFmpeg с libopus или задайте upstream_audio_format: wav.",
	)
	OpusFailed = message(
		"Cannot encode audio as Ogg Opus.", "无法将音频编码为 Ogg Opus。", "音声を Ogg Opus に変換できません。",
		"오디오를 Ogg Opus로 인코딩할 수 없습니다.", "Не удалось преобразовать аудио в Ogg Opus.",
	)
	FFmpegFull       = message("Full", "完整版", "フル版", "전체 버전", "Полная версия")
	FFmpegLite       = message("Lite", "Lite 版", "Lite 版", "Lite 버전", "Lite")
	FFmpegOther      = message("Other build", "其他构建", "その他のビルド", "기타 빌드", "Другая сборка")
	FFmpegConfigured = message("Configured path", "指定路径", "指定パス", "지정 경로", "Путь из настроек")
	FFmpegAdjacent   = message("Adapter directory", "主程序同目录", "アダプターと同じフォルダー", "어댑터와 같은 폴더", "Папка адаптера")
	FFmpegSystem     = message("System PATH", "系统 PATH", "システムの PATH", "시스템 PATH", "Системная переменная PATH")
	FFmpegBadPath    = message(
		"No executable at ffmpeg_path: %s. Trying other locations.", "在 ffmpeg_path 指定的位置找不到可执行文件：%s。继续查找其他位置。",
		"ffmpeg_path の指定先に実行ファイルがありません：%s。ほかの場所を検索します。", "ffmpeg_path에 지정한 위치에서 실행 파일을 찾을 수 없습니다: %s. 다른 경로를 확인합니다.",
		"По пути ffmpeg_path не найден исполняемый файл: %s. Продолжаем поиск.",
	)
	FFmpegProbeFailed = message(
		"%s  ·  %s  ·  %v. Trying other locations.", "%s  ·  %s  ·  %v，继续查找。",
		"%s  ·  %s  ·  %v。検索を続けます。", "%s  ·  %s  ·  %v. 다른 경로를 확인합니다.",
		"%s  ·  %s  ·  %v. Продолжаем поиск.",
	)
	FFmpegNotFound = message(
		"FFmpeg unavailable", "未找到可用的 FFmpeg", "FFmpeg が見つかりません", "FFmpeg를 찾지 못했습니다", "FFmpeg недоступен",
	)
	FFmpegWAVOnly = message(
		"%v  ·  Only mono %d Hz PCM16 WAV is supported.", "%v  ·  仅支持 %d Hz 单声道 PCM16 WAV。",
		"%v  ·  %d Hz モノラルの PCM16 WAV のみ処理できます。", "%v  ·  %d Hz 모노 PCM16 WAV만 지원됩니다.",
		"%v  ·  Только монофонические WAV (%d Гц, PCM16).",
	)
	FFmpegTimeout = message(
		"FFmpeg version check timed out or was cancelled", "FFmpeg 版本探测超时或已取消",
		"FFmpeg のバージョン確認がタイムアウトしたか、キャンセルされました", "FFmpeg 버전 확인 시간이 초과되었거나 취소되었습니다",
		"Истекло время проверки версии FFmpeg или проверка отменена",
	)
	FFmpegCannotRun      = message("Cannot run ffmpeg -version", "无法运行 ffmpeg -version", "ffmpeg -version を実行できません", "ffmpeg -version을 실행할 수 없습니다", "Не удалось выполнить ffmpeg -version")
	FFmpegUnknownVersion = message("Unrecognized FFmpeg version", "无法识别 FFmpeg 版本", "FFmpeg のバージョンを判別できません", "FFmpeg 버전을 확인할 수 없습니다", "Не удалось определить версию FFmpeg")
)
