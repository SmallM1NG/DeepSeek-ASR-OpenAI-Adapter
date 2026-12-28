package i18n

var (
	HTTPOtherRequest = message("Other request", "其他请求", "その他のリクエスト", "기타 요청", "Другой запрос")
	HTTPOtherFormat  = message("Other format", "其他格式", "その他の形式", "기타 형식", "Другой формат")

	HTTPUnknownEndpoint = message(
		"Unknown endpoint.", "未知的 API 端点。", "不明なエンドポイントです。", "알 수 없는 엔드포인트입니다.", "Неизвестный адрес API.",
	)
	HTTPMethodNotAllowed = message(
		"Use %s for this endpoint.",
		"请使用 %s 方法访问此端点。",
		"このエンドポイントには %s メソッドを使用してください。",
		"이 엔드포인트에는 %s 메서드를 사용하세요.",
		"Для этого адреса используйте метод %s.",
	)
	HTTPInvalidBearerToken = message(
		"Missing or invalid Bearer token.", "缺少 Bearer 令牌或令牌无效。",
		"Bearer トークンが指定されていないか、無効です。", "Bearer 토큰이 없거나 유효하지 않습니다.",
		"Токен Bearer отсутствует или недействителен.",
	)
	HTTPAtCapacity = message(
		"The adapter is at capacity. Please retry later.",
		"适配器已达到并发请求上限，请稍后重试。",
		"アダプターの同時リクエスト数が上限に達しました。しばらくしてから再試行してください。",
		"어댑터의 동시 요청 수가 한도에 도달했습니다. 잠시 후 다시 시도하세요.",
		"Достигнут лимит одновременных запросов к адаптеру. Повторите попытку позже.",
	)
	HTTPExpectedMultipart = message(
		"Expected multipart/form-data with file and model.",
		"请使用 multipart/form-data 提交 file 和 model 字段。",
		"file と model を含む multipart/form-data 形式で送信してください。",
		"file 및 model 필드를 포함한 multipart/form-data 형식으로 전송하세요.",
		"Отправьте запрос в формате multipart/form-data с полями file и model.",
	)

	HTTPInvalidFields = message(
		"Invalid multipart field name or too many fields.",
		"multipart 表单字段名无效或字段过多。",
		"マルチパートのフィールド名が無効か、フィールド数が多すぎます。",
		"멀티파트 필드 이름이 유효하지 않거나 필드가 너무 많습니다.",
		"Недопустимое имя поля или слишком много полей в запросе multipart.",
	)
	HTTPDuplicateField = message(
		"Duplicate field.", "字段重复。", "フィールドが重複しています。", "필드가 중복되었습니다.", "Поле указано несколько раз.",
	)
	HTTPEmptyFile = message(
		"The audio file is empty.", "音频文件为空。", "音声ファイルが空です。", "오디오 파일이 비어 있습니다.", "Аудиофайл пуст.",
	)
	HTTPInvalidFileField = message(
		"Upload a single file under the file field.", "请在 file 字段中上传一个文件。",
		"file フィールドにファイルを 1 つだけアップロードしてください。", "file 필드에 파일을 하나만 업로드하세요.",
		"Загрузите один файл в поле file.",
	)
	HTTPFieldTooLarge = message(
		"Form field exceeds 64 KiB.", "表单字段大小超过 64 KiB。",
		"フォームのフィールドが 64 KiB を超えています。", "폼 필드 크기가 64 KiB를 초과합니다.",
		"Размер поля формы превышает 64 КиБ.",
	)
	HTTPUnsupportedParameter = message(
		"This parameter is not supported.", "不支持此参数。",
		"このパラメーターはサポートされていません。", "이 매개변수는 지원되지 않습니다.", "Этот параметр не поддерживается.",
	)
	HTTPMissingField = message(
		"Missing required field: %s.", "缺少必填字段：%s。",
		"必須フィールド %s がありません。", "필수 필드가 누락되었습니다: %s.", "Отсутствует обязательное поле: %s.",
	)
	HTTPModelNotFound = message(
		"Set model to %s.", "请将模型名称设为 %s。",
		"モデル名を %s に設定してください。", "모델 이름을 %s로 설정하세요.",
		"Укажите модель %s.",
	)
	HTTPStreamingUnsupported = message(
		"Streaming is not supported. Set stream=false.", "不支持流式输出，请设置 stream=false。",
		"ストリーミングには対応していません。stream=false を指定してください。",
		"스트리밍은 지원되지 않습니다. stream=false로 설정하세요.",
		"Потоковая передача не поддерживается. Укажите stream=false.",
	)
	HTTPUnsupportedFormat = message(
		"Only json and text are supported.", "仅支持 json 和 text 格式。",
		"対応する形式は json と text のみです。", "json 및 text 형식만 지원됩니다.", "Поддерживаются только форматы json и text.",
	)
	HTTPMultipartReadFailed = message(
		"Unable to read multipart request.", "无法读取 multipart 请求。",
		"マルチパートリクエストを読み取れませんでした。", "멀티파트 요청을 읽을 수 없습니다.", "Не удалось прочитать запрос multipart.",
	)
	HTTPUploadTimeout = message(
		"The audio upload timed out.", "音频上传超时。",
		"音声のアップロードがタイムアウトしました。", "오디오 업로드 시간이 초과되었습니다.",
		"Истекло время загрузки аудио.",
	)
	HTTPResponseWriteFailed = message(
		"Could not send the response to the client.", "无法向客户端发送响应。",
		"クライアントに応答を送信できませんでした。", "클라이언트에 응답을 보낼 수 없습니다.",
		"Не удалось отправить ответ клиенту.",
	)

	HTTPInternalError = message(
		"The adapter could not process the request.", "适配器无法处理此请求。",
		"アダプターがリクエストを処理できませんでした。", "어댑터가 요청을 처리하지 못했습니다.", "Адаптер не смог обработать запрос.",
	)
	HTTPFileTooLarge = message(
		"The upload exceeds the configured size limit.", "上传内容超过配置的大小上限。",
		"アップロードのサイズが設定された上限を超えています。", "업로드 크기가 설정된 한도를 초과합니다.",
		"Размер загружаемых данных превышает заданный лимит.",
	)
	HTTPKeyCheckTimeout = message(
		"DeepSeek key check timed out.", "验证 DeepSeek 密钥超时。",
		"DeepSeek のキーの検証がタイムアウトしました。", "DeepSeek 키 확인 시간이 초과되었습니다.",
		"Истекло время ожидания проверки ключа DeepSeek.",
	)
	HTTPKeyCheckFailed = message(
		"Could not verify the key with DeepSeek.", "无法通过 DeepSeek 验证密钥。",
		"DeepSeek でキーを検証できませんでした。", "DeepSeek에서 키를 확인할 수 없습니다.",
		"Не удалось проверить ключ в DeepSeek.",
	)
	HTTPAudioTooLong = message(
		"Audio exceeds max_duration_seconds.", "音频时长超过 max_duration_seconds 设置的上限。",
		"音声の長さが max_duration_seconds の上限を超えています。", "오디오 길이가 max_duration_seconds에 설정된 한도를 초과합니다.",
		"Длительность аудио превышает значение max_duration_seconds.",
	)
	HTTPInvalidAudio = message(
		"Invalid audio or unsupported media format.", "音频无效或媒体格式不受支持。",
		"音声が無効か、メディア形式がサポートされていません。", "오디오가 유효하지 않거나 지원되지 않는 미디어 형식입니다.",
		"Некорректные аудиоданные или неподдерживаемый формат медиафайла.",
	)
	HTTPFFmpegUnavailable = message(
		"FFmpeg is unavailable. Use mono PCM16 WAV at the server's configured sample rate or install FFmpeg.",
		"FFmpeg 不可用。请上传与服务端采样率一致的单声道 PCM16 WAV 文件，或安装 FFmpeg。",
		"FFmpeg が使えません。サーバーの設定と同じサンプリング周波数のモノラル PCM16 WAV を使うか、FFmpeg をインストールしてください。",
		"FFmpeg를 사용할 수 없습니다. 서버의 샘플링 주파수와 일치하는 모노 PCM16 WAV를 사용하거나 FFmpeg를 설치하세요.",
		"FFmpeg недоступен. Загрузите монофонический WAV PCM16 с частотой, заданной на сервере, или установите FFmpeg.",
	)
	HTTPProcessingTimeout = message(
		"Audio processing or transcription timed out.", "音频处理或转写超时。",
		"音声処理または文字起こしがタイムアウトしました。", "오디오 처리 또는 음성 인식 시간이 초과되었습니다.",
		"Истекло время ожидания обработки аудио или распознавания речи.",
	)
	HTTPAudioRejected = message(
		"DeepSeek rejected the audio.", "DeepSeek 拒绝了此音频。",
		"DeepSeek が音声を受け付けませんでした。", "DeepSeek에서 오디오를 거부했습니다.", "DeepSeek отклонил аудио.",
	)
	HTTPUpstreamAuthError = message(
		"Check the adapter's DeepSeek credentials.", "请检查适配器中配置的 DeepSeek 凭据。",
		"アダプターに設定した DeepSeek の認証情報を確認してください。", "어댑터에 설정된 DeepSeek 인증 정보를 확인하세요.",
		"Проверьте учётные данные DeepSeek в настройках адаптера.",
	)
	HTTPKeyRejected = message(
		"DeepSeek rejected the supplied API key.", "DeepSeek 拒绝了提供的 API 密钥。",
		"DeepSeek が指定された API キーを受け付けませんでした。", "DeepSeek에서 제공된 API 키를 거부했습니다.",
		"DeepSeek отклонил указанный API-ключ.",
	)
	HTTPInsufficientQuota = message(
		"Insufficient DeepSeek account balance.", "DeepSeek 账户余额不足。",
		"DeepSeek アカウントの残高が不足しています。", "DeepSeek 계정 잔액이 부족합니다.", "Недостаточно средств на счёте DeepSeek.",
	)
	HTTPTranscriptionTimeout = message(
		"DeepSeek transcription timed out.", "DeepSeek 转写超时。",
		"DeepSeek の文字起こしがタイムアウトしました。", "DeepSeek 음성 인식 시간이 초과되었습니다.",
		"Истекло время ожидания распознавания речи в DeepSeek.",
	)
	HTTPRateLimited = message(
		"DeepSeek rate limit exceeded.", "请求频率超过 DeepSeek 的限制。",
		"DeepSeek のリクエスト頻度の上限を超えました。", "DeepSeek 요청 빈도 한도를 초과했습니다.",
		"Превышен лимит частоты запросов к DeepSeek.",
	)
	HTTPServiceUnavailable = message(
		"DeepSeek is temporarily unavailable.", "DeepSeek 暂时不可用。",
		"現在 DeepSeek を利用できません。", "일시적으로 DeepSeek를 사용할 수 없습니다.", "DeepSeek временно недоступен.",
	)
	HTTPUpstreamError = message(
		"Could not obtain a valid response from DeepSeek.", "未能从 DeepSeek 获取有效响应。",
		"DeepSeek から有効な応答を取得できませんでした。", "DeepSeek에서 유효한 응답을 받지 못했습니다.",
		"Не удалось получить корректный ответ от DeepSeek.",
	)
)
