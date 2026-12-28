package i18n

var (
	UsageReceived  = message("Received", "收到请求", "受信", "요청 수신", "Запрос")
	UsageUploaded  = message("Uploaded", "上传完成", "受領完了", "업로드 완료", "Загружено")
	UsagePrepared  = message("Prepared", "音频就绪", "音声準備", "준비 완료", "Подготовка")
	UsageRetry     = message("Retry", "上游重试", "再試行", "재시도", "Повтор")
	UsageConfirmed = message("Recognized", "识别完成", "認識完了", "인식 완료", "Распознано")
	UsageChunkDone = message("Chunk done", "分片完成", "分割処理", "청크 완료", "Фрагмент")

	UsageAudio = message(
		"%.3f s  ·  preprocessing %s",
		"%.3f 秒  ·  预处理 %s",
		"%.3f 秒  ·  前処理 %s",
		"%.3f초  ·  전처리 %s",
		"%.3f с  ·  обработка за %s",
	)
	UsageChunks   = message("%d chunks", "%d 个分片", "%d チャンク", "청크 %d개", "частей: %d")
	UsageChunk    = message("chunk %d", "第 %d 片", "チャンク %d", "%d번 청크", "часть %d")
	UsageUpstream = message(
		"%.3f s  ·  upstream %s",
		"%.3f 秒  ·  上游耗时 %s",
		"%.3f 秒  ·  API 応答 %s",
		"%.3f초  ·  API 응답 %s",
		"%.3f с  ·  ответ API за %s",
	)
	UsageRateLimited = message("rate limited", "请求限流", "レート制限", "요청 제한", "лимит запросов")
	UsageUnavailable = message("unavailable", "服务暂不可用", "一時利用不可", "일시 이용 불가", "сервис недоступен")
	UsageRetryDelay  = message(
		"wait %s for retry %d",
		"%s 后第 %d 次重试",
		"%s 後に %d 回目の再試行",
		"%s 후 %d번째 재시도",
		"через %s, попытка №%d",
	)
)

var (
	UsageTranscribed    = message("Completed", "转写完成", "処理完了", "변환 완료", "Готово")
	UsageTranscript     = message("Transcript", "转写正文", "文字起こし", "전사 내용", "Текст")
	UsageSucceeded      = message("Succeeded", "请求成功", "成功", "요청 성공", "Успешно")
	UsageFailed         = message("Failed", "请求失败", "失敗", "요청 실패", "Ошибка")
	UsageCanceled       = message("Canceled", "请求取消", "取り消し", "요청 취소", "Отмена")
	UsageReason         = message("Reason", "失败原因", "原因", "사유", "Причина")
	UsageRequestTime    = message("total %s", "耗时 %s", "処理時間 %s", "처리 시간 %s", "время запроса %s")
	UsageClientCanceled = message(
		"The client canceled the request.",
		"客户端取消了请求。",
		"クライアントがリクエストを取り消しました。",
		"클라이언트가 요청을 취소했습니다.",
		"Клиент отменил запрос.",
	)

	UsageBilling  = message("This call", "本次费用", "今回の料金", "이번 비용", "За запрос")
	UsageEstimate = message(
		"audio %.3f s → %d s billable",
		"识别 %.3f 秒 → 计费 %d 秒",
		"認識 %.3f 秒 → 課金対象 %d 秒",
		"인식 %.3f초 → 과금 대상 %d초",
		"Аудио %.3f с → к оплате %d с",
	)
	UsagePartial = message("Partial", "分片费用", "一部の料金", "부분 비용", "Частично")
	UsageCounted = message(
		"Chunks counted: %d", "已计入 %d 片", "%d 区間分", "청크 %d개 반영", "Учтено частей: %d",
	)
	UsageCost  = message("est. CNY %s", "预估 ¥%s", "概算 %s 人民元", "예상 %s위안", "около %s CNY")
	UsageBelow = message("est. < CNY %s", "预估 < ¥%s", "概算 %s 人民元未満", "예상 %s위안 미만", "менее %s CNY")
)

var (
	UsageSession  = message("This run", "会话累计", "今回の実行", "이번 실행", "За сеанс")
	UsageHistory  = message("All time", "历史累计", "通算", "전체 누적", "Всего")
	UsageRestored = message("Restored", "历史明细", "通算内訳", "누적 내역", "Загружено")
	UsageEmpty    = message("No transcriptions yet.", "暂无转写记录。", "履歴はありません。", "인식 기록이 없습니다.", "Запросов пока нет.")
	UsageAllOK    = message("%d OK  ·  avg %s", "成功 %d  ·  平均 %s", "成功 %d  ·  平均 %s", "성공 %d  ·  평균 %s", "Успешно: %d  ·  ср. %s")
	UsageCounts   = message(
		"%d OK / %d failed  ·  avg %s",
		"成功 %d / 失败 %d  ·  平均 %s",
		"成功 %d / 失敗 %d  ·  平均 %s",
		"성공 %d / 실패 %d  ·  평균 %s",
		"Успешно: %d, ошибок: %d  ·  ср. %s",
	)
	UsageTotal      = message("audio %s", "音频 %s", "音声 %s", "오디오 %s", "аудио %s")
	UsageDuration   = message("%g s", "%g 秒", "%g 秒", "%g초", "%g с")
	UsageTotalTime  = message("Total request time %s", "总耗时 %s", "総処理時間 %s", "총 처리 시간 %s", "Общее время запросов %s")
	UsageBillable   = message("%d s billable", "计费 %d 秒", "課金対象 %d 秒", "과금 대상 %d초", "к оплате %d с")
	UsageStorage    = message("Save stats", "统计保存", "統計保存", "통계 저장", "Сохранение")
	UsageSaveFailed = message(
		"Save failed. Will retry after the next transcription.",
		"保存失败，将在下次转写结束后重试。",
		"保存に失敗しました。次の文字起こし後に再試行します。",
		"저장 실패. 다음 음성 인식이 끝나면 다시 시도합니다.",
		"Сбой записи. Повторим после следующего распознавания.",
	)
)
