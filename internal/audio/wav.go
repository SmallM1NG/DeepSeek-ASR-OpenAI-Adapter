package audio

import (
	"encoding/binary"
	"io"
)

// pcmFormat is the 16-byte WAVEFORMAT payload shared by the reader and writer.
func pcmFormat(rate int) [16]byte {
	var b [16]byte
	binary.LittleEndian.PutUint16(b[0:], 1) // linear PCM
	binary.LittleEndian.PutUint16(b[2:], 1) // mono
	binary.LittleEndian.PutUint32(b[4:], uint32(rate))
	binary.LittleEndian.PutUint32(b[8:], uint32(rate*2))
	binary.LittleEndian.PutUint16(b[12:], 2)
	binary.LittleEndian.PutUint16(b[14:], 16)
	return b
}

const wavHeaderBytes = 44

func newWAV(pcmBytes, rate int) []byte {
	wav := make([]byte, wavHeaderBytes+pcmBytes)
	copy(wav, "RIFF")
	binary.LittleEndian.PutUint32(wav[4:], uint32(len(wav)-8))
	copy(wav[8:], "WAVEfmt ")
	format := pcmFormat(rate)
	binary.LittleEndian.PutUint32(wav[16:], uint32(len(format)))
	copy(wav[20:], format[:])
	copy(wav[36:], "data")
	binary.LittleEndian.PutUint32(wav[40:], uint32(pcmBytes))
	return wav
}

func wavFromPCM(pcm []byte, rate int) []byte {
	wav := newWAV(len(pcm), rate)
	copy(wav[wavHeaderBytes:], pcm)
	return wav
}

// nativePCM returns (nil, nil) for inputs requiring FFmpeg. Check the entire
// RIFF layout first: a decoder may also silently drop additional data chunks.
func nativePCM(f io.ReaderAt, size int64, rate int) (*io.SectionReader, error) {
	var b [16]byte
	if _, err := f.ReadAt(b[:12], 0); err != nil || string(b[:4]) != "RIFF" ||
		string(b[8:12]) != "WAVE" || int64(binary.LittleEndian.Uint32(b[4:]))+8 != size {
		return nil, nil
	}
	offset := int64(12)
	var formatAt int64
	var pcm *io.SectionReader
	// Bound the number of metadata reads even on adversarial files.
	for i := 0; i < 128 && offset+8 <= size; i++ {
		if _, err := f.ReadAt(b[:8], offset); err != nil {
			return nil, ErrInvalid
		}
		n := int64(binary.LittleEndian.Uint32(b[4:]))
		offset += 8
		if n > size-offset {
			return nil, ErrInvalid
		}
		switch string(b[:4]) {
		case "fmt ":
			if pcm == nil && n >= 16 {
				formatAt = offset
			}
		case "data":
			if pcm != nil {
				return nil, ErrInvalid
			}
			pcm = io.NewSectionReader(f, offset, n)
		}
		offset += n + n%2 // RIFF chunks are word-aligned.
	}
	if offset != size { // Truncated chunk, missing padding, or exhausted scan budget.
		return nil, ErrInvalid
	}
	if pcm == nil || formatAt == 0 {
		return nil, nil
	}
	if _, err := f.ReadAt(b[:], formatAt); err != nil || b != pcmFormat(rate) {
		return nil, nil
	}
	return pcm, nil
}
