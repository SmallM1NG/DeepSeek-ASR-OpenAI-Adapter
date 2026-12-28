package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"os/exec"
	"strconv"
	"testing"
	"time"
)

func TestOpusSamplesFFmpeg(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	ffmpeg := opusTestEncoder(t, ctx).FFmpeg
	for _, tc := range []struct {
		name, frame, bitrate, vbr string
		channels, samples         int
	}{
		{"one sample", "20", "16k", "on", 1, 1},
		{"short frames", "2.5", "64k", "on", 1, 48001},
		{"255-byte packets", "20", "102k", "off", 1, 48000},
		{"stereo", "40", "192k", "on", 2, 115789},
		{"long packets", "60", "48k", "off", 1, 95001},
		{"limit", "20", "16k", "on", 1, 120 * 48000},
		{"over limit", "20", "16k", "on", 1, 120*48000 + 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pcm := make([]byte, tc.samples*tc.channels*2)
			if tc.samples < 120*48000 {
				for i := range pcm {
					pcm[i] = byte(i * 31)
				}
			}
			cmd := exec.CommandContext(ctx, ffmpeg, "-v", "error", "-f", "s16le", "-ar", "48000",
				"-ac", strconv.Itoa(tc.channels), "-i", "pipe:0", "-c:a", "libopus", "-frame_duration", tc.frame,
				"-b:a", tc.bitrate, "-vbr", tc.vbr, "-f", "ogg", "pipe:1")
			cmd.Stdin = bytes.NewReader(pcm)
			data, err := cmd.Output()
			if err != nil {
				t.Fatal(err)
			}
			if got, ok := opusSamples(data); !ok || got != int64(tc.samples) {
				t.Fatalf("got (%d, %t), want (%d, true)", got, ok, tc.samples)
			}
		})
	}
}

// Assemble small pages so structural mutations can be tested with valid CRCs,
// even without an FFmpeg installation.
func opusTestPage(seq uint32, flags byte, granule uint64, packets ...[]byte) []byte {
	le := binary.LittleEndian
	p := make([]byte, 27)
	copy(p, "OggS")
	p[5] = flags
	le.PutUint64(p[6:], granule)
	le.PutUint32(p[14:], 123)
	le.PutUint32(p[18:], seq)
	for _, packet := range packets {
		for range len(packet) / 255 {
			p = append(p, 255)
		}
		p = append(p, byte(len(packet)%255))
	}
	p[26] = byte(len(p) - 27)
	for _, packet := range packets {
		p = append(p, packet...)
	}
	le.PutUint32(p[22:], oggCRC(p))
	return p
}

func TestOpusTagsPadding(t *testing.T) {
	head := opusTestPage(0, 2, 0, []byte("OpusHead\x01\x01\x00\x00\x80\xbb\x00\x00\x00\x00\x00"))
	tags := []byte("OpusTags\x01\x00\x00\x00v\x01\x00\x00\x00\x03\x00\x00\x00a=b")
	end := opusTestPage(2, 4, 960, []byte{0xf8, 0xff, 0xfe})
	stream := func(pad []byte) []byte {
		return bytes.Join([][]byte{head, opusTestPage(1, 0, 0, append(tags, pad...)), end}, nil)
	}
	for _, pad := range [][]byte{{1}, {0, 1, 0}, {0, 0, 2}} {
		if _, ok := opusSamples(stream(pad)); ok {
			t.Errorf("accepted nonzero padding %x", pad)
		}
	}
	data := stream(make([]byte, 512)) // Padding spans multiple Ogg lacing segments.
	b, err := PrepareBatch(context.Background(), upload(t, data), "", 1, Output{PassthroughOggOpus: true})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	got, err := b.Read(0)
	if err != nil || !b.DirectOpus() || b.Len() != 1 || b.Duration() != 20*time.Millisecond || !bytes.Equal(got, data) {
		t.Fatalf("zero-padded Opus was not passed through unchanged: %v", err)
	}
}

func TestOpusSamplesRejectsTampering(t *testing.T) {
	head := []byte("OpusHead\x01\x01\x38\x01\x80\xbb\x00\x00\x00\x00\x00")
	tags := []byte("OpusTags\x01\x00\x00\x00v\x01\x00\x00\x00\x03\x00\x00\x00a=b")
	silence := []byte{0xf8, 0xff, 0xfe} // 20 ms
	pages := [][]byte{
		opusTestPage(0, 2, 0, head), opusTestPage(1, 0, 0, tags),
		opusTestPage(2, 0, 1920, silence, silence), opusTestPage(3, 4, 2500, silence),
	}
	data := bytes.Join(pages, nil)
	if got, ok := opusSamples(data); !ok || got != 2500-312 || !bytes.Equal(data, bytes.Join(pages, nil)) {
		t.Fatalf("valid stream: got (%d, %t) or input changed", got, ok)
	}
	reject := func(t *testing.T, b []byte) {
		t.Helper()
		if n, ok := opusSamples(b); ok || n != 0 {
			t.Fatalf("accepted invalid stream (%d bytes): %d samples", len(b), n)
		}
	}
	for i := range data {
		reject(t, data[:i])
	}
	reject(t, append(bytes.Clone(data), data...))
	reject(t, append(bytes.Clone(data), 0))
	badCRC := bytes.Clone(data)
	badCRC[len(badCRC)-1] ^= 1
	reject(t, badCRC)

	for _, tc := range []struct {
		name         string
		page, offset int
		value        byte
	}{
		{"capture", 0, 0, 'o'}, {"version", 0, 4, 1}, {"missing BOS", 0, 5, 0},
		{"head magic", 0, 28, 0}, {"head version", 0, 36, 2}, {"no channels", 0, 37, 0},
		{"surround", 0, 37, 6}, {"large pre-skip", 0, 39, 2}, {"mapping", 0, 46, 1},
		{"tags granule", 1, 6, 1}, {"tags magic", 1, 28, 0}, {"vendor size", 1, 39, 255},
		{"comment count", 1, 44, 255}, {"comment size", 1, 48, 255},
		{"bad vendor UTF-8", 1, 40, 255}, {"bad field name", 1, 49, 1}, {"missing equals", 1, 50, 0},
		{"second BOS", 2, 5, 2}, {"early EOS", 2, 5, 4}, {"continued", 2, 5, 1},
		{"unknown flags", 2, 5, 128}, {"multiplexed", 2, 14, 9}, {"sequence gap", 2, 18, 3},
		{"empty page", 2, 26, 0}, {"incomplete packet", 2, 28, 255}, {"wrong TOC duration", 2, 29, 0xf0},
		{"wrong intermediate granule", 2, 6, 0}, {"missing EOS", 3, 5, 0},
		{"overshoot", 3, 7, 12}, {"excess trimming", 3, 7, 6}, {"negative granule", 3, 13, 128},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mutated := append([][]byte(nil), pages...)
			p := bytes.Clone(pages[tc.page])
			p[tc.offset] = tc.value
			binary.LittleEndian.PutUint32(p[22:], oggCRC(p))
			mutated[tc.page] = p
			reject(t, bytes.Join(mutated, nil))
		})
	}
	for _, end := range [][]byte{
		opusTestPage(2, 4, 312, silence),          // no playable samples
		opusTestPage(2, 4, 960, silence, silence), // trims an entire packet
		opusTestPage(2, 4, 960, nil, silence),
		opusTestPage(2, 4, 960, []byte{0xf8}),
	} {
		reject(t, bytes.Join([][]byte{pages[0], pages[1], end}, nil))
	}
}

func TestOpusSamplesPacketFraming(t *testing.T) {
	for _, tc := range []struct {
		packet []byte
		want   int64
	}{
		{[]byte{0x18, 1}, 2880},         // SILK 60 ms
		{[]byte{0x61, 1, 2}, 960},       // Hybrid 2 x 10 ms
		{[]byte{0x82, 1, 1, 2, 3}, 240}, // CELT 2 x 2.5 ms, VBR
		{append([]byte{0xfa, 252, 1}, make([]byte, 257)...), 1920},
		{[]byte{0xfb, 0xc3, 1, 1, 2, 1, 2, 3, 4, 0}, 2880},
		{append([]byte{0xfb, 0x41, 255, 0, 1}, make([]byte, 254)...), 960},
		{append([]byte{0x83, 48}, make([]byte, 48)...), 5760},
		{nil, 0}, {[]byte{0xf8}, 0}, {make([]byte, 1277), 0},
		{[]byte{0xf9, 1, 2, 3}, 0}, {[]byte{0xfa, 252}, 0}, {[]byte{0xfa, 1, 1}, 0},
		{[]byte{0xfb, 0}, 0}, {[]byte{0xfb, 7, 1, 2, 3, 4, 5, 6, 7}, 0},
		{[]byte{0xfb, 0x41}, 0}, {[]byte{0xfb, 0x41, 3, 1}, 0},
		{[]byte{0xfb, 0x83, 1, 2, 1, 2}, 0}, {[]byte{0xfb, 0x82, 0, 1}, 0},
	} {
		if got := opusPacketSamples(tc.packet); got != tc.want {
			t.Errorf("packet %.8x...: got %d, want %d", tc.packet, got, tc.want)
		}
	}
}
