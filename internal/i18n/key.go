package i18n

var (
	KeyPrompt = message(
		"Enter your DeepSeek API key (input hidden): ", "请输入 DeepSeek API Key（输入不会显示）：",
		"DeepSeek API キーを入力してください（入力は表示されません）：", "DeepSeek API 키를 입력하세요(입력 내용은 표시되지 않음): ",
		"Введите ключ API DeepSeek (ввод скрыт): ",
	)
	KeyCancelled = message("Key entry cancelled.", "密钥读取已取消。", "キーの入力をキャンセルしました。", "키 입력이 취소되었습니다.", "Ввод ключа отменён.")
	KeyInvalid   = message(
		"Enter a valid DeepSeek API key without spaces.", "请输入有效的 DeepSeek API Key，不能含空格。",
		"空白を含まない有効な DeepSeek API キーを入力してください。", "공백 없이 유효한 DeepSeek API 키를 입력하세요.",
		"Введите действующий ключ API DeepSeek без пробелов.",
	)
	KeyOK = message(
		"DeepSeek API key valid  ·  Funds available", "DeepSeek 密钥有效  ·  账户有可用余额",
		"DeepSeek API キーは有効です。利用可能な残高があります。", "DeepSeek API 키가 유효하며 사용 가능한 잔액이 있습니다.",
		"Ключ API DeepSeek действителен, на счёте есть средства.",
	)
	KeyDenied = message(
		"DeepSeek denied access. Check the key and account permissions.", "DeepSeek 拒绝访问，请检查密钥和账户权限。",
		"DeepSeek にアクセスを拒否されました。キーとアカウントの権限を確認してください。",
		"DeepSeek에서 접근을 거부했습니다. 키와 계정 권한을 확인하세요.",
		"DeepSeek отказал в доступе. Проверьте ключ и права учётной записи.",
	)
	KeyNoBalance = message(
		"The DeepSeek account has no available funds.", "DeepSeek 账户无可用余额。",
		"DeepSeek アカウントに利用可能な残高がありません。", "DeepSeek 계정에 사용 가능한 잔액이 없습니다.",
		"На счёте DeepSeek нет доступных средств.",
	)
	KeyLimited = message(
		"Too many key checks. Try again later.", "密钥检查过于频繁，请稍后再试。",
		"キー確認の回数が多すぎます。しばらくしてから再試行してください。", "키 확인 요청이 너무 많습니다. 잠시 후 다시 시도하세요.",
		"Слишком много проверок ключа. Повторите попытку позже.",
	)
	KeyTimeout = message(
		"The request timed out. The key's status is unknown.", "请求超时，暂时无法确认密钥状态。",
		"タイムアウトしたため、キーの状態を確認できませんでした。", "요청 시간이 초과되어 키 상태를 확인할 수 없습니다.",
		"Время ожидания истекло. Статус ключа неизвестен.",
	)
	KeyUnknown = message(
		"Could not verify the key. Check your network or try again later.", "无法确认密钥状态，请检查网络或稍后再试。",
		"キーを確認できませんでした。ネットワーク接続を確認するか、しばらくしてから再試行してください。",
		"키를 확인할 수 없습니다. 네트워크를 확인하거나 잠시 후 다시 시도하세요.",
		"Не удалось проверить ключ. Проверьте подключение к сети или повторите попытку позже.",
	)
)
