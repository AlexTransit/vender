package sound

// MP3 -> PCM cache.
// go-mp3 decodes any MP3 to 16-bit LE stereo, even from mono sources.
// We normalize to mono float32 once, so playback never touches the decoder
// and key sounds start without delay.

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"sync"

	mp3 "github.com/hajimehoshi/go-mp3"
)

// mp3ReaderToMonoPCMPath decodes an MP3 file into mono float32 and reports
// the file's sample rate.
func mp3ReaderToMonoPCMPath(path string) ([]float32, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	return mp3ReaderToMonoPCM(f)
}

// mp3ReaderToMonoPCM decodes MP3 into mono float32 and reports the file's
// sample rate.
func mp3ReaderToMonoPCM(r io.Reader) ([]float32, int, error) {
	dec, err := mp3.NewDecoder(r)
	if err != nil {
		return nil, 0, fmt.Errorf("mp3 decode: %w", err)
	}
	raw, err := io.ReadAll(dec)
	if err != nil {
		return nil, 0, fmt.Errorf("mp3 read: %w", err)
	}
	return stereoLE16ToMono(raw), dec.SampleRate(), nil
}

// stereoLE16ToMono converts interleaved 16-bit LE stereo bytes to mono float32.
func stereoLE16ToMono(raw []byte) []float32 {
	// go-mp3 always outputs stereo; a sample frame is 4 bytes.
	frames := len(raw) / 4
	out := make([]float32, 0, frames)
	for i := 0; i < frames; i++ {
		l := int16(binary.LittleEndian.Uint16(raw[4*i:]))
		r := int16(binary.LittleEndian.Uint16(raw[4*i+2:]))
		out = append(out, float32(int32(l)+int32(r))/2/32768)
	}
	return out
}

// clampFloat clamps v into [-1, 1].
func clampFloat(v float32) float32 {
	if v > 1 {
		return 1
	}
	if v < -1 {
		return -1
	}
	return v
}

// pcmCache holds preloaded sounds in memory.
type pcmCache struct {
	mu     sync.RWMutex
	items  map[string][]float32
	sample int // sample rate of stored PCM
}

func newPCMCache(sampleRate int) *pcmCache {
	return &pcmCache{items: map[string][]float32{}, sample: sampleRate}
}

func (c *pcmCache) put(key string, pcm []float32) {
	c.mu.Lock()
	c.items[key] = pcm
	c.mu.Unlock()
}

func (c *pcmCache) get(key string) ([]float32, bool) {
	c.mu.RLock()
	pcm, ok := c.items[key]
	c.mu.RUnlock()
	return pcm, ok
}

// resampleTo converts mono float32 PCM to the target sample rate (linear).
func resampleTo(pcm []float32, fromRate, toRate int) []float32 {
	if fromRate == toRate || len(pcm) == 0 {
		return pcm
	}
	ratio := float64(fromRate) / float64(toRate)
	n := int(float64(len(pcm)) / ratio)
	out := make([]float32, n)
	for i := 0; i < n; i++ {
		pos := float64(i) * ratio
		j := int(pos)
		frac := float32(pos - float64(j))
		if j+1 < len(pcm) {
			out[i] = pcm[j]*(1-frac) + pcm[j+1]*frac
		} else {
			out[i] = pcm[j]
		}
	}
	return out
}
