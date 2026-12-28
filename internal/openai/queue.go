package openai

import (
	"container/list"
	"context"
	"sync"
	"time"

	"deepseek-asr-openai-adapter/internal/eventlog"
	"deepseek-asr-openai-adapter/internal/i18n"
	"deepseek-asr-openai-adapter/internal/usage"
)

type requestQueue struct {
	mu        sync.Mutex
	available int
	maxQueued int
	timeout   time.Duration
	waiting   list.List // FIFO of channels closed on direct slot handoff
}

// Only admitted callers must release a slot. Cancellation needs no HTTP error.
func (q *requestQueue) acquire(ctx context.Context, mayWait bool) (bool, *apiError) {
	if ctx.Err() != nil {
		return false, nil
	}
	q.mu.Lock()
	if q.available > 0 {
		q.available--
		q.mu.Unlock()
		return true, nil
	}
	if !mayWait || q.maxQueued == 0 {
		q.mu.Unlock()
		return false, busy(i18n.HTTPAtCapacity)
	}
	if q.waiting.Len() >= q.maxQueued {
		q.mu.Unlock()
		// The final HTTP 429 record includes the reason; don't print it twice.
		return false, busy(i18n.HTTPQueueFull)
	}
	started := time.Now()
	ready := make(chan struct{})
	waiter := q.waiting.PushBack(ready)
	position := q.waiting.Len()
	q.mu.Unlock()

	req := usage.From(ctx)
	if req != nil {
		req.Progress(eventlog.Info, i18n.QueueWaiting, i18n.QueueJoined, position, q.maxQueued, usage.Elapsed(q.timeout))
	}
	timer := time.NewTimer(q.timeout - time.Since(started))
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	case <-ready:
		// A grant can race both cancellation and the timer firing.
		if elapsed := time.Since(started); ctx.Err() == nil && elapsed < q.timeout {
			if req != nil {
				req.Progress(eventlog.Info, i18n.QueueRunning, i18n.QueueAdmitted, usage.Elapsed(elapsed))
			}
			return true, nil
		}
	}

	q.mu.Lock()
	select {
	case <-ready:
		q.releaseLocked() // The slot was already transferred to this waiter.
	default:
		q.waiting.Remove(waiter)
	}
	q.mu.Unlock()
	if ctx.Err() != nil {
		if req != nil {
			req.Progress(eventlog.Warn, i18n.LogQueue, i18n.QueueCanceled, usage.Elapsed(time.Since(started)))
		}
		return false, nil
	}
	if req != nil {
		req.Progress(eventlog.Warn, i18n.LogQueue, i18n.QueueTimedOut, usage.Elapsed(time.Since(started)))
	}
	return false, busy(i18n.HTTPQueueTimeout)
}

func (q *requestQueue) release() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.releaseLocked()
}

func (q *requestQueue) releaseLocked() {
	// Reserve the slot for the oldest waiter before a new arrival can take it.
	if next := q.waiting.Front(); next != nil {
		close(q.waiting.Remove(next).(chan struct{}))
	} else {
		q.available++
	}
}
