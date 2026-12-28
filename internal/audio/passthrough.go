package audio

import (
	"bytes"
	"encoding/binary"
	"unicode/utf8"
)

// opusSamples counts playable samples per channel at the Ogg Opus clock rate
// (48 kHz). Admit only ordinary, zero-origin streams with page-local packets;
// leave other layouts to FFmpeg. The caller bounds file size and duration.
func opusSamples(data []byte) (int64, bool) {
	if len(data) < 27 {
		return 0, false
	}
	le := binary.LittleEndian
	serial := le.Uint32(data[14:])
	var preSkip, decoded int64
	for seq := uint32(0); len(data) != 0; seq++ {
		page := opusPage(data, serial, seq)
		if page == nil {
			return 0, false
		}
		data = data[len(page):]
		granule := int64(le.Uint64(page[6:]))
		laces := page[27 : 27+int(page[26])]
		body := page[27+len(laces):]
		if seq < 2 {
			// Each header must occupy its own page and end on it.
			if granule != 0 {
				return 0, false
			}
			for _, n := range laces[:len(laces)-1] {
				if n != 255 {
					return 0, false
				}
			}
			if seq == 0 {
				if len(body) != 19 || string(body[:8]) != "OpusHead" || body[8] != 1 ||
					(body[9] != 1 && body[9] != 2) || body[18] != 0 {
					return 0, false
				}
				preSkip = int64(le.Uint16(body[10:]))
				if preSkip > 312 { // Larger than libopus encoder delay; possibly a cropped stream.
					return 0, false
				}
			} else if !validOpusTags(body) {
				return 0, false
			}
			continue
		}

		var last int64
		size := 0
		for _, n := range laces {
			size += int(n)
			if n == 255 {
				continue
			}
			last = opusPacketSamples(body[:size])
			if last == 0 {
				return 0, false
			}
			decoded += last
			body, size = body[size:], 0
		}
		if len(data) == 0 {
			// Only EOS may trim padding, and never a whole packet.
			if granule <= decoded-last || granule > decoded || granule <= preSkip {
				return 0, false
			}
			return granule - preSkip, true
		}
		if granule != decoded {
			return 0, false
		}
	}
	return 0, false
}

// opusPage checks the complete lacing table and page before exposing its body.
func opusPage(data []byte, serial, seq uint32) []byte {
	le := binary.LittleEndian
	if len(data) < 27 || string(data[:4]) != "OggS" || data[4] != 0 ||
		le.Uint32(data[14:]) != serial || le.Uint32(data[18:]) != seq {
		return nil
	}
	end := 27 + int(data[26])
	if end > len(data) || end == 27 || data[end-1] == 255 {
		return nil
	}
	for _, n := range data[27:end] {
		end += int(n)
	}
	flags := byte(0)
	if seq == 0 {
		flags |= 2 // BOS
	}
	if end == len(data) {
		flags |= 4 // EOS
	}
	if end > len(data) || data[5] != flags || oggCRC(data[:end]) != le.Uint32(data[22:]) {
		return nil
	}
	return data[:end]
}

// Ogg uses the non-reflected CRC-32 polynomial with no initial/final XOR.
var oggCRCTable = func() (table [256]uint32) {
	for i := range table {
		v := uint32(i) << 24
		for range 8 {
			if v&0x80000000 != 0 {
				v = v<<1 ^ 0x04c11db7
			} else {
				v <<= 1
			}
		}
		table[i] = v
	}
	return table
}()

func oggCRC(page []byte) uint32 {
	var crc uint32
	for i, b := range page {
		if i >= 22 && i < 26 {
			b = 0
		}
		crc = crc<<8 ^ oggCRCTable[byte(crc>>24)^b]
	}
	return crc
}

func validOpusTags(p []byte) bool {
	if len(p) < 16 || string(p[:8]) != "OpusTags" {
		return false
	}
	// A length-prefixed vendor string, then a count and that many strings.
	vendor := binary.LittleEndian.Uint32(p[8:])
	if vendor > uint32(len(p)-16) || !utf8.Valid(p[12:12+vendor]) {
		return false
	}
	p = p[12+vendor:]
	count := binary.LittleEndian.Uint32(p)
	p = p[4:]
	for range count {
		if len(p) < 4 {
			return false
		}
		n := binary.LittleEndian.Uint32(p)
		p = p[4:]
		if n > uint32(len(p)) || !utf8.Valid(p[:n]) {
			return false
		}
		key, _, found := bytes.Cut(p[:n], []byte("="))
		if !found || len(key) == 0 {
			return false
		}
		for _, c := range key {
			if c < 0x20 || c > 0x7d {
				return false
			}
		}
		p = p[n:]
	}
	// Allow zero padding after the declared comments, but no other trailing data.
	return len(bytes.Trim(p, "\x00")) == 0
}

// opusPacketSamples validates the RFC 6716 section 3 framing, not the encoded
// audio. Reject zero-byte frames and return zero for any unsupported packet.
func opusPacketSamples(p []byte) int64 {
	if len(p) < 2 {
		return 0
	}
	toc := p[0]
	p = p[1:]
	config := toc >> 3
	var frame int
	switch {
	case config < 12: // SILK
		frame = [...]int{480, 960, 1920, 2880}[config&3]
	case config < 16: // Hybrid
		frame = 480 << (config & 1)
	default: // CELT
		frame = 120 << (config & 3)
	}

	count, vbr := 1, false
	switch toc & 3 {
	case 1:
		count = 2
	case 2:
		count, vbr = 2, true
	case 3:
		control := p[0]
		p = p[1:]
		count, vbr = int(control&63), control&128 != 0
		if control&64 != 0 {
			for {
				if len(p) == 0 {
					return 0
				}
				n := int(p[0])
				p = p[1:]
				pad := min(n, 254)
				if pad > len(p) {
					return 0
				}
				p = p[:len(p)-pad]
				if n != 255 {
					break
				}
			}
		}
	}
	samples := count * frame
	if samples == 0 || samples > 5760 { // 120 ms
		return 0
	}
	// VBR sizes precede the frame data. Debit each explicit size from
	// the available payload; the last frame gets the remaining bytes.
	for vbr && count > 1 {
		if len(p) == 0 {
			return 0
		}
		n := int(p[0])
		p = p[1:]
		if n >= 252 {
			if len(p) == 0 {
				return 0
			}
			n += 4 * int(p[0])
			p = p[1:]
		}
		if n == 0 || n >= len(p) {
			return 0
		}
		p = p[:len(p)-n]
		count--
	}
	if len(p) == 0 || len(p)%count != 0 || len(p)/count > 1275 {
		return 0
	}
	return int64(samples)
}
