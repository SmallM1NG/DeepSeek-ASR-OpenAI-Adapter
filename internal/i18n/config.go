package i18n

var (
	ConfigMissing = message(
		"Cannot find %s. Copy config.example.yaml to config.yaml or specify a path with --config.",
		"找不到 %s，请将 config.example.yaml 复制为 config.yaml，或用 --config 指定路径。",
		"%s が見つかりません。config.example.yaml を config.yaml にコピーするか、--config でパスを指定してください。",
		"%s 파일을 찾을 수 없습니다. config.example.yaml을 config.yaml로 복사하거나 --config로 경로를 지정하세요.",
		"Файл %s не найден. Скопируйте config.example.yaml в config.yaml или укажите путь через --config.",
	)
	ConfigProblem = message("Configuration %s: %w", "配置文件 %s：%w", "設定ファイル %s：%w", "설정 파일 %s: %w", "Файл настроек %s: %w")
	ConfigLine    = message(
		"YAML error on line %d. Check field names, types and indentation.",
		"YAML 第 %d 行配置错误，请检查字段名、类型和缩进。",
		"YAML の %d 行目にエラーがあります。項目名、型、インデントを確認してください。",
		"YAML %d번째 줄에 오류가 있습니다. 필드 이름, 자료형, 들여쓰기를 확인하세요.",
		"Ошибка YAML в строке %d. Проверьте имена полей, типы и отступы.",
	)
	ConfigYAML = message(
		"Cannot parse the YAML configuration.", "无法解析 YAML，请检查配置文件内容。",
		"YAML 設定を解析できません。", "YAML 설정을 읽을 수 없습니다.", "Не удалось разобрать настройки YAML.",
	)
	ConfigDocuments = message(
		"The configuration must contain a single YAML document.", "配置文件只允许一个 YAML 文档。",
		"設定ファイルには YAML ドキュメントを 1 つだけ記述してください。", "설정 파일에는 YAML 문서가 하나만 있어야 합니다.",
		"Файл настроек должен содержать ровно один документ YAML.",
	)
	ConfigListen = message(
		"Set listen to an address and port, for example 127.0.0.1:8000.",
		"listen 需要指定监听地址和端口，例如 127.0.0.1:8000。",
		"listen にアドレスとポートを指定してください（例：127.0.0.1:8000）。",
		"listen에 주소와 포트를 지정하세요. 예: 127.0.0.1:8000",
		"В поле listen укажите адрес и порт, например 127.0.0.1:8000.",
	)
	ConfigPassthrough = message(
		"Leave both keys empty in passthrough mode. Use fixed mode for an adapter key.",
		"passthrough 模式请留空两个密钥；如需代理密钥，请使用 fixed 模式。",
		"passthrough モードでは両方のキーを空にしてください。アダプター用のキーを使う場合は fixed を指定してください。",
		"passthrough 모드에서는 두 키를 모두 비워 두세요. 어댑터용 키를 사용하려면 fixed 모드를 선택하세요.",
		"В режиме passthrough оставьте оба ключа пустыми. Чтобы задать ключ адаптера, выберите fixed.",
	)
	ConfigFixed = message(
		"Fixed mode requires two different nonempty keys, using only visible ASCII characters without spaces.",
		"fixed 模式需要两个不同的非空密钥，且仅允许不含空格的可见 ASCII 字符。",
		"fixed モードでは異なるキーを 2 つ指定してください。空欄にはできません。空白を除く表示可能な ASCII 文字のみ使用できます。",
		"fixed 모드에서는 서로 다른 두 키를 모두 입력하세요. 공백을 제외한 표시 가능한 ASCII 문자만 허용됩니다.",
		"В режиме fixed задайте два разных непустых ключа. Допустимы только печатные символы ASCII без пробелов.",
	)
	ConfigMode = message(
		"Set auth.mode to passthrough or fixed.", "auth.mode 只允许 passthrough 或 fixed。",
		"auth.mode は passthrough または fixed に設定してください。", "auth.mode를 passthrough 또는 fixed로 설정하세요.",
		"Для auth.mode выберите passthrough или fixed.",
	)
	ConfigPrice = message(
		"price_cny_per_hour must be a finite, nonnegative number.", "price_cny_per_hour 必须为非负的有限数值。",
		"price_cny_per_hour には 0 以上の有限の数値を指定してください。", "price_cny_per_hour는 0 이상의 유한한 수여야 합니다.",
		"Значение price_cny_per_hour должно быть конечным неотрицательным числом.",
	)
	ConfigDataDir = message(
		"Set data_dir to a directory path.", "请将 data_dir 设为有效的目录路径。",
		"data_dir にディレクトリのパスを指定してください。", "data_dir에 디렉터리 경로를 지정하세요.",
		"Укажите путь к каталогу в data_dir.",
	)
	ConfigTempDir = message(
		"Set temp_dir to a directory path or an empty string.", "temp_dir 请填写目录路径或空字符串。",
		"temp_dir はディレクトリのパスか空文字列にしてください。", "temp_dir에는 디렉터리 경로 또는 빈 문자열을 지정하세요.",
		"Укажите в temp_dir путь к каталогу или пустую строку.",
	)
	ConfigSilenceRange = message(
		"silence_search_start_seconds must exceed silence_search_end_seconds, or set both to 0.",
		"silence_search_start_seconds 必须大于 silence_search_end_seconds，或将两项都设为 0。",
		"silence_search_start_seconds は silence_search_end_seconds より大きくするか、両方を 0 にしてください。",
		"silence_search_start_seconds를 silence_search_end_seconds보다 크게 지정하거나 둘 다 0으로 설정하세요.",
		"Задайте silence_search_start_seconds больше silence_search_end_seconds или установите оба значения в 0.",
	)
	ConfigMinimum = message(
		"%s must be at least %d.", "%s 不能小于 %d。", "%s は %d 以上にしてください。",
		"%s 값은 %d 이상이어야 합니다.", "Минимальное значение %s: %d.",
	)
	ConfigRange = message(
		"%s must be between %d and %d.", "%s 需要在 %d 和 %d 之间。",
		"%s には %d 以上 %d 以下の値を指定してください。", "%s 값은 %d 이상 %d 이하여야 합니다.",
		"Допустимый диапазон для %s: от %d до %d.",
	)
)
