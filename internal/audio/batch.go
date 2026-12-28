package audio

import (
	"bytes"
	"context"
	"errors"
	"os"
	"sync"
	"time"
)

// Never propagate the spool path to logs or HTTP errors.
var errSpool = errors.New("cannot access temporary audio storage")

type part struct {
	end    int64 // exclusive offset in the spool, in stored bytes
	pcmEnd int64 // cumulative decoded PCM byte count, independent of compression
}

// A single chunk stays in memory. For longer recordings the private spool
// holds either raw PCM (WAV headers added on read) or complete Ogg files.
type Batch struct {
	parts       []part
	rate        int
	cuts        SplitOptions
	tempDir     string
	direct      bool
	opusEncoder *OpusEncoder
	mu          sync.RWMutex
	single      []byte
	spool       *os.File
}

func (b *Batch) Len() int { return len(b.parts) }

// DirectOpus reports whether the original compressed file is sent unchanged.
func (b *Batch) DirectOpus() bool { return b.direct }

func (b *Batch) offset(i int) int64 {
	if i == 0 {
		return 0
	}
	return b.parts[i-1].end
}

func (b *Batch) pcmSize() int64 {
	if b.Len() == 0 {
		return 0
	}
	return b.parts[b.Len()-1].pcmEnd
}

// Divide before multiplying to avoid overflow on long recordings. Convert
// cumulative offsets so fractional nanoseconds never accumulate across cuts.
func (b *Batch) timestamp(pcmBytes int64) time.Duration {
	if pcmBytes == 0 {
		return 0
	}
	perSecond := int64(b.rate * 2)
	seconds, remainder := pcmBytes/perSecond, pcmBytes%perSecond
	return time.Duration(seconds)*time.Second + time.Duration(remainder)*time.Second/time.Duration(perSecond)
}

func (b *Batch) ChunkDuration(i int) time.Duration {
	end := b.timestamp(b.parts[i].pcmEnd)
	if i == 0 {
		return end
	}
	return end - b.timestamp(b.parts[i-1].pcmEnd)
}

func (b *Batch) Duration() time.Duration {
	return b.timestamp(b.pcmSize())
}

func (b *Batch) appendPCM(ctx context.Context, pcm []byte, last bool) error {
	single := last && b.spool == nil
	data := pcm
	if b.opusEncoder != nil {
		var err error
		data, err = b.opusEncoder.encode(ctx, pcm)
		if err != nil {
			return err
		}
	} else if single {
		data = wavFromPCM(pcm, b.rate)
	}
	if single {
		b.single = data
	} else {
		if b.spool == nil {
			f, err := os.CreateTemp(b.tempDir, "asr-chunks-*")
			if err != nil {
				return errSpool
			}
			b.spool = f
		}
		if _, err := b.spool.Write(data); err != nil {
			return errSpool
		}
	}
	b.parts = append(b.parts, part{end: b.offset(b.Len()) + int64(len(data)), pcmEnd: b.pcmSize() + int64(len(pcm))})
	return nil
}

// Read returns an independent file for zero-based chunk i. Reads may run
// concurrently and in any order, including retries of the same chunk.
func (b *Batch) Read(i int) ([]byte, error) {
	if i < 0 || i >= b.Len() {
		return nil, os.ErrInvalid
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.single != nil {
		return bytes.Clone(b.single), nil
	}
	if b.spool == nil {
		return nil, os.ErrClosed
	}
	start := b.offset(i)
	n := int(b.parts[i].end - start)
	var data, payload []byte
	if b.opusEncoder == nil {
		data = newWAV(n, b.rate)
		payload = data[wavHeaderBytes:]
	} else {
		data = make([]byte, n)
		payload = data
	}
	if _, err := b.spool.ReadAt(payload, start); err != nil {
		return nil, errSpool
	}
	return data, nil
}

func (b *Batch) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.single = nil
	f := b.spool
	if f == nil {
		return nil
	}
	b.spool = nil
	if err := errors.Join(f.Close(), os.Remove(f.Name())); err != nil {
		return errSpool
	}
	return nil
}
