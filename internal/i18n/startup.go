package i18n

var (
	SectionRuntime  = message("Program and files", "程序与文件", "プログラムとファイル", "프로그램 및 파일", "Программа и файлы")
	SectionAccess   = message("Network and authentication", "监听与鉴权", "接続と認証", "연결 및 인증", "Сеть и авторизация")
	SectionAudio    = message("Local audio input", "本地音频输入", "ローカル音声入力", "로컬 오디오 입력", "Локальный приём аудио")
	SectionEncoding = message("Audio sent to DeepSeek", "发送给 DeepSeek 的音频", "DeepSeek に送信する音声", "DeepSeek에 보낼 오디오", "Аудио для DeepSeek")
	SectionLimits   = message("Recording limits and splitting", "录音限制与分片", "録音の上限と分割", "녹음 제한과 분할", "Ограничения и разделение записи")
	SectionRequests = message("Local concurrency and retries", "本地并发与重试", "ローカルの同時処理と再試行", "로컬 동시 처리 및 재시도", "Локальные запросы и повторы")
	SectionUsage    = message("Logs, usage and cost", "日志、用量与费用", "ログ、利用統計、料金", "로그, 사용량 및 요금", "Журналы, статистика и расходы")
	LogListen       = message("Address", "监听地址", "待受先", "수신 주소", "Адрес")
	LogTemp         = message("Temp dir", "临时目录", "一時領域", "임시 폴더", "Врем. путь")
	TempReady       = message("Write and cleanup OK", "写入与清理正常", "書き込み・削除可能", "쓰기 및 삭제 가능", "Запись и удаление доступны")
	LogTrack        = message("Input", "输入音轨", "入力音声", "입력 오디오", "Аудиовход")
	LogSplit        = message("Max chunk", "分片上限", "区間上限", "구간 상한", "Фрагмент")
	LogSilence      = message("Quiet cut", "静音搜索", "無音探索", "무음 탐색", "Паузы")
	LogPreprocess   = message("Prepare", "准备超时", "準備期限", "준비 제한", "Подготовка")
	LogProcessing   = message("Total", "处理超时", "処理期限", "처리 제한", "Обработка")
	SearchRange     = message("%d to %d s before cap", "上限前 %d 秒至前 %d 秒", "上限の %d 秒前から %d 秒前まで", "상한 %d초 전부터 %d초 전까지", "За %d–%d с до границы")
	SearchDisabled  = message("Off; cut at the limit", "已关闭，按上限切分", "無効（上限で分割）", "끔 (상한에서 분할)", "Выключено, разрез по лимиту")
	TempCleaned     = message("Removed stale workspaces: %d", "已清理 %d 个残留工作目录", "未使用の作業ディレクトリを %d 件削除しました", "남은 작업 디렉터리 %d개 삭제", "Удалено старых рабочих каталогов: %d")
	TempSkipped     = message("Could not safely remove %d stale workspaces.", "有 %d 个残留工作目录无法安全清理。", "作業ディレクトリ %d 件を安全に削除できません。", "작업 디렉터리 %d개를 안전하게 삭제하지 못했습니다.", "Не удалось безопасно удалить рабочих каталогов: %d.")
	TempCloseFailed = message("Could not remove the temporary audio workspace.", "未能清理本次音频临时目录。", "音声の一時ディレクトリを削除できません。", "오디오 임시 디렉터리를 삭제하지 못했습니다.", "Не удалось удалить временный каталог аудио.")
	LogDecoderPath  = message("FFmpeg exe", "FFmpeg路径", "実行パス", "실행 경로", "Путь")
	LogUsageTotal   = message("Audio cost", "时长费用", "音声料金", "인식 비용", "Расходы")
	StatsSaved      = message("Saved to stats.json", "累计保存至 stats.json", "stats.json に累積保存", "stats.json에 누적 저장", "Сохранение в stats.json")
	LogUpload       = message("Max upload", "上传上限", "容量上限", "최대 용량", "Размер")
	LogDuration     = message("Max length", "时长上限", "時間上限", "최대 길이", "Длина")
	LogRequests     = message("Requests", "请求并发", "同時処理", "동시 요청", "Запросы")
	LogChunks       = message("Chunks", "分片并发", "同時送信", "동시 청크", "Фрагменты")
	LogTimeout      = message("Per try", "单次超时", "試行期限", "시도 제한", "На попытку")
	LogRetries      = message("Retries", "重试上限", "再試行", "재시도", "Повторы")
	LogCapacity     = message("Capacity", "并发设置", "同時処理", "처리 한도", "Нагрузка")
	Capacity        = message("%d requests  ·  %d queue slots  ·  %d parallel chunks", "请求 %d  ·  排队 %d  ·  分片 %d", "%d 件  ·  待機 %d 件  ·  同時送信 %d 件", "요청 %d개  ·  대기 %d개  ·  동시 청크 %d개", "Запросы: %d  ·  очередь: %d  ·  фрагменты: %d")
	Seconds         = message("%d s", "%d 秒", "%d 秒", "%d초", "%d с")
	ParallelLimit   = message("Up to %d at once", "最多同时处理 %d 个", "同時に最大 %d 件", "최대 %d개 동시 처리", "До %d одновременно")
	RetryLimit      = message("%d  ·  HTTP 429 / 503", "%d 次  ·  HTTP 429 / 503", "%d 回  ·  HTTP 429 / 503", "%d회  ·  HTTP 429 / 503", "%d  ·  HTTP 429 / 503")
	KeySkipped      = message("Skipped in local check", "本地自检不验证密钥", "ローカル確認では省略", "로컬 점검에서는 생략", "Пропущена при локальной проверке")

	HelpCheck = message(
		"Check local settings, port, storage and FFmpeg, then exit without contacting DeepSeek",
		"检查本地配置、端口、存储和 FFmpeg 后退出，不访问 DeepSeek",
		"設定、ポート、保存先、FFmpeg を確認して終了（DeepSeek には接続しません）",
		"DeepSeek에 연결하지 않고 설정, 포트, 저장소, FFmpeg를 확인한 뒤 종료",
		"Проверить настройки, порт, хранилище и FFmpeg без обращения к DeepSeek и выйти",
	)
	CreatedConfig = message(
		"Created a default configuration at %s", "已创建默认配置：%s", "既定の設定ファイルを作成しました：%s",
		"기본 설정 파일 생성: %s", "Создан файл с настройками по умолчанию: %s",
	)
	CheckReady = message(
		"Local checks complete. Ready to start.", "本地自检完成，适配器可以启动。",
		"確認完了。起動できます。", "로컬 점검 완료. 시작할 수 있습니다.",
		"Проверка пройдена. Можно запускать.",
	)
	PortBusy = message(
		"Address %s is already in use. Stop the other process or change listen.", "地址 %s 已被占用。请停止占用端口的程序或修改 listen。",
		"%s は使用中です。他のプロセスを停止するか、listen を変更してください。",
		"%s 주소가 이미 사용 중입니다. 다른 프로세스를 중지하거나 listen을 변경하세요.",
		"Адрес %s уже занят. Остановите другой процесс или измените listen.",
	)
	TempFailed = message(
		"Cannot write or remove temporary uploads: %w", "无法写入或清理上传临时文件：%w",
		"アップロード用の一時ファイルを書き込むか削除できません：%w", "업로드 임시 파일을 쓰거나 삭제할 수 없습니다: %w",
		"Не удалось записать или удалить временный файл загрузки: %w",
	)
	LogFolder = message(
		"Keep %d days  ·  %s", "保留 %d 天  ·  %s", "保存期間 %d 日  ·  %s", "%d일 보관  ·  %s", "Хранение: %d дн.  ·  %s",
	)
	LogConsoleOnly = message("Console only", "仅输出到终端", "端末のみ", "터미널에만 출력", "Только в консоли")
	LogProblem     = message(
		"Cannot write or clean up log files. Console logging remains active: %v",
		"写入或清理失败，终端仍会输出日志：%v",
		"書き込みまたは整理に失敗しました。端末への出力は続行します：%v",
		"로그 파일을 쓰거나 정리하지 못했습니다. 콘솔 출력은 계속됩니다: %v",
		"Ошибка записи или очистки журналов. Вывод в консоль продолжится: %v",
	)
	StatsProblem = message(
		"Cannot load or save %s. Check the file and permissions. Using session totals only.",
		"无法读取或保存 %s，请检查内容和权限。本次仅使用内存统计。",
		"%s を読み書きできません。内容と権限を確認してください。今回はセッション内のみ集計します。",
		"%s 파일을 읽거나 저장할 수 없습니다. 내용과 권한을 확인하세요. 이번 세션만 집계합니다.",
		"Не удалось прочитать или сохранить %s. Проверьте файл и права. Учёт только за сеанс.",
	)
	QueueLimits = message(
		"%d slots  ·  Max wait %d s", "最多 %d 个请求  ·  最长等待 %d 秒",
		"待機上限 %d 件  ·  最大待ち時間 %d 秒", "최대 %d개  ·  최대 대기 시간 %d초",
		"Мест: %d  ·  Ожидание до %d с",
	)
	QueueOff = message("Off  ·  HTTP 429 when busy", "已关闭  ·  并发已满时直接返回 HTTP 429", "無効  ·  混雑時は HTTP 429", "꺼짐  ·  처리 한도 도달 시 HTTP 429", "Отключена  ·  При перегрузке HTTP 429")
)
