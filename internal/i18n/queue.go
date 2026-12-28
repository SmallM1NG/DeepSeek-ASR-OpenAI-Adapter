package i18n

var (
	HTTPQueueFull = message(
		"The transcription queue is full. Please retry later.",
		"转写队列已满，请稍后重试。",
		"文字起こしの待ち行列が満杯です。しばらくしてから再試行してください。",
		"음성 인식 대기열이 가득 찼습니다. 잠시 후 다시 시도하세요.",
		"Очередь на распознавание речи заполнена. Повторите попытку позже.",
	)
	HTTPQueueTimeout = message(
		"Timed out waiting in the transcription queue. Please retry later.",
		"转写请求排队超时，请稍后重试。",
		"文字起こしの順番待ちがタイムアウトしました。しばらくしてから再試行してください。",
		"음성 인식 대기 시간이 초과되었습니다. 잠시 후 다시 시도하세요.",
		"Истекло время ожидания в очереди на распознавание речи. Повторите попытку позже.",
	)
	QueueWaiting = message("Queued", "等待处理", "順番待ち", "대기 중", "В очереди")
	QueueRunning = message("Admitted", "开始处理", "処理開始", "처리 시작", "В работе")
	QueueJoined  = message(
		"Position %d/%d  ·  Max wait %s", "队列位置 %d/%d  ·  最长等待 %s",
		"待ち順 %d/%d  ·  最大待ち時間 %s", "대기 순번 %d/%d  ·  최대 대기 시간 %s",
		"Позиция %d/%d  ·  Ожидание до %s",
	)
	QueueAdmitted = message(
		"Queue wait %s", "排队耗时 %s", "待ち時間 %s", "대기 시간 %s", "Ожидание в очереди: %s",
	)
	QueueCanceled = message(
		"Canceled after %s in queue", "排队时请求已取消  ·  已等待 %s",
		"待機中にキャンセル  ·  待ち時間 %s", "대기 중 요청 취소  ·  대기 시간 %s", "Отменён после ожидания: %s",
	)
	QueueTimedOut = message(
		"Queue wait timed out after %s",
		"排队超时  ·  已等待 %s",
		"順番待ちがタイムアウト  ·  待ち時間 %s",
		"대기 시간 초과  ·  대기 시간 %s",
		"Истекло время ожидания в очереди: %s",
	)
)
