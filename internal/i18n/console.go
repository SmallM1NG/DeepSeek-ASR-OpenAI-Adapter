package i18n

var (
	HelpUsage  = message("Usage: %s [options]", "用法：%s [选项]", "使い方：%s [オプション]", "사용법: %s [옵션]", "Запуск: %s [параметры]")
	HelpConfig = message("Path to the YAML configuration", "本地 YAML 配置文件路径", "YAML 設定ファイルのパス", "YAML 설정 파일 경로", "Путь к файлу настроек YAML")
	HelpListen = message(
		"Override the listen address for this run (host:port)", "仅本次运行覆盖监听地址（主机:端口）",
		"今回の起動時のみ待ち受けアドレスを上書き（ホスト:ポート）", "이번 실행에만 수신 대기 주소 지정(호스트:포트)",
		"Переопределить адрес только для текущего запуска (хост:порт)",
	)
	HelpVersion = message("Show the version and exit", "显示版本号并退出", "バージョンを表示して終了", "버전 표시 후 종료", "Показать версию и выйти")
	HelpKey     = message(
		"Check the DeepSeek API key and available balance without starting the server",
		"仅检测 DeepSeek API Key 和余额是否可用，不启动服务",
		"サーバーを起動せずに DeepSeek API キーと残高の有無を確認",
		"서버를 시작하지 않고 DeepSeek API 키와 잔액 사용 가능 여부 확인",
		"Проверить ключ API DeepSeek и наличие средств без запуска сервера",
	)
	HelpShow    = message("Show this help", "显示帮助", "このヘルプを表示", "도움말 표시", "Показать эту справку")
	HelpInvalid = message(
		"Invalid command-line arguments. Run with --help for usage.", "命令行参数无效，请使用 --help 查看用法。",
		"コマンドライン引数が正しくありません。--help で使い方を確認してください。", "잘못된 명령줄 인수입니다. --help로 사용법을 확인하세요.",
		"Неверные параметры командной строки. Вызовите --help для справки.",
	)

	LogConfig      = message("Config", "配置文件", "設定", "설정 파일", "Настройки")
	LogFiles       = message("Log files", "日志文件", "ログ保存", "로그 파일", "Журналы")
	LogEnvironment = message("Platform", "运行环境", "実行環境", "실행 환경", "Платформа")
	LogQueue       = message("Queue", "请求排队", "待ち行列", "대기열", "Очередь")
	LogRate        = message("Est. rate", "预估单价", "概算単価", "예상 단가", "Тариф")
	LogStats       = message("Statistics", "用量统计", "使用統計", "사용 통계", "Статистика")
	LogAuth        = message("Auth mode", "鉴权方式", "認証方式", "인증 방식", "Доступ")
	LogKey         = message("Key check", "密钥检查", "キー確認", "키 확인", "Ключ API")
	LogServer      = message("Server", "转写服务", "サーバー", "서버", "Сервер")
	LogChecks      = message("Self-check", "自检结果", "確認結果", "점검 결과", "Проверка")
	LogNetwork     = message("Network", "网络访问", "外部接続", "네트워크", "Сеть")

	ListenFailed = message("Cannot listen on %s: %w", "监听 %s 失败：%w", "%s で待ち受けできません：%w", "%s에서 수신 대기할 수 없습니다: %w", "Не удалось открыть адрес %s: %w")
	Rate         = message(
		"CNY %g per audio hour  ·  Round up to whole seconds per chunk",
		"每小时音频 ¥%g  ·  每个分片按秒向上取整",
		"音声 1 時間あたり %g 人民元  ·  区間ごとに秒単位で切り上げ",
		"오디오 1시간당 %g위안  ·  청크별로 초 단위 올림",
		"%g CNY за час аудио  ·  Округление вверх до секунд по фрагментам",
	)
	StatsOff = message(
		"Request logging and usage statistics are off.", "请求日志与统计已关闭",
		"リクエストログと統計は無効です。", "요청 로그와 통계가 꺼져 있습니다.", "Журнал запросов и статистика отключены.",
	)
	StatsMemory = message(
		"Session only  ·  no statistics file", "会话累计仅保存在内存中", "今回の実行のみ。統計ファイルの保存なし。",
		"이번 실행만 집계하며 통계 파일을 저장하지 않습니다.", "Только за текущий сеанс, без файла статистики.",
	)
	Passthrough = message(
		"passthrough  ·  Client: DeepSeek API key", "密钥透传  ·  客户端填写 DeepSeek API Key",
		"キー転送  ·  入力: DeepSeek API キー", "키 전달  ·  클라이언트: DeepSeek API 키",
		"Сквозной  ·  В клиенте: ключ DeepSeek",
	)
	FixedAuth = message(
		"fixed  ·  Client: adapter_key", "固定密钥  ·  客户端填写 adapter_key",
		"固定キー  ·  入力: adapter_key", "고정 키  ·  클라이언트: adapter_key",
		"Фиксированный  ·  В клиенте: adapter_key",
	)
	LogClientKey = message(
		"Missing or invalid Bearer token. Use %s in the client.", "缺少 Bearer 令牌或令牌无效。客户端请填写 %s。",
		"Bearer トークンが無効または未設定です。クライアントに %s を設定してください。",
		"Bearer 토큰이 없거나 유효하지 않습니다. 클라이언트에 %s 값을 입력하세요.",
		"Токен Bearer отсутствует или недействителен. Укажите %s в клиенте.",
	)
	CheckingKey = message(
		"In the background after startup", "服务启动后在后台验证",
		"起動後にバックグラウンドで確認", "시작 후 백그라운드에서 확인", "В фоне после запуска",
	)
	StartupWarning = message(
		"%v The server will keep running.", "%v 服务继续运行。", "%v サーバーはそのまま稼働します。", "%v 서버는 계속 실행됩니다.", "%v Сервер продолжит работу.",
	)
	CheckOff = message(
		"Startup check disabled", "已关闭启动时验证", "起動時の確認は無効です。", "시작 시 확인 꺼짐", "Проверка при запуске отключена",
	)
	Serving = message(
		"http://%s/v1  ·  Ctrl+C: stop", "http://%s/v1  ·  Ctrl+C 停止",
		"http://%s/v1  ·  Ctrl+C 終了", "http://%s/v1  ·  Ctrl+C 종료", "http://%s/v1  ·  Ctrl+C: стоп",
	)
	NetworkWarning = message(
		"Not loopback-only. Protect keys and audio with HTTPS or a trusted network.",
		"允许非本机连接，请用 HTTPS 或可信网络保护密钥和音频。",
		"外部接続を許可しています。キーと音声は HTTPS または信頼できるネットワークで送信してください。",
		"외부 연결 허용 중. HTTPS 또는 신뢰할 수 있는 네트워크로 키와 오디오를 보호하세요.",
		"Доступ извне. Передавайте ключи и аудио по HTTPS или в доверенной сети.",
	)
	Stopping = message("Shutting down. No longer accepting new requests.", "正在停止服务，不再接收新请求。", "新しいリクエストの受け付けを停止しています…", "새 요청 수신을 중지하는 중…", "Прекращаем приём новых запросов…")
)
