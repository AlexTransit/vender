package sound

// Mixer sums active voices into one mono stream.
//
// Voices:
//   - main: one exclusive voice, started by playing a file; a new main
//     playback replaces the previous one (modal).
//   - overlay: non-exclusive voices (keyBeep, moneyIn, TTS), up to maxOverlay.
//
// All voices are preloaded float32 mono PCM, so overlay sounds (key beeps)
// start without any delay.

import (
	"encoding/binary"
	"math"
	"sync"
	"time"
)

const maxOverlay = 3

type voice struct {
	pcm  []float32
	pos  int
	mu   sync.Mutex
	done chan struct{} // closed when pcm is exhausted
}

func newVoice(pcm []float32) *voice {
	return &voice{pcm: pcm, done: make(chan struct{})}
}

// read copies up to len(dst) samples into dst, advancing position.
// Returns the number of samples read; 0 means the voice is finished.
func (v *voice) read(dst []float32) int {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.pos >= len(v.pcm) {
		return 0
	}
	n := copy(dst, v.pcm[v.pos:])
	v.pos += n
	if v.pos >= len(v.pcm) {
		close(v.done)
	}
	return n
}

// Mixer mixes main + overlay voices into a buffer of samples.
type Mixer struct {
	mu       sync.RWMutex
	main     *voice
	overlays []*voice
	volume   float64 // [0, 1+]
	// sampleRate of the output stream
	sampleRate int
}

func NewMixer(sampleRate int) *Mixer {
	return &Mixer{sampleRate: sampleRate, volume: 1}
}

func (m *Mixer) SetVolume(v float64) {
	m.mu.Lock()
	m.volume = v
	m.mu.Unlock()
}

func (m *Mixer) Volume() float64 {
	m.mu.RLock()
	v := m.volume
	m.mu.RUnlock()
	return v
}

// PlayMain replaces the current main voice with pcm and starts it.
func (m *Mixer) PlayMain(pcm []float32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(pcm) == 0 {
		return
	}
	m.main = newVoice(pcm)
	// closing done immediately if pcm is empty (shouldn't happen, but safe)
	if len(pcm) == 0 {
		close(m.main.done)
	}
}

// PlayOverlay adds an overlay voice. If the overlay limit is reached,
// the oldest overlay is dropped.
func (m *Mixer) PlayOverlay(pcm []float32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(pcm) == 0 {
		return
	}
	m.overlays = append(m.overlays, newVoice(pcm))
	if len(m.overlays) > maxOverlay {
		m.overlays = m.overlays[len(m.overlays)-maxOverlay:]
	}
}

// StopMain stops the main voice.
func (m *Mixer) StopMain() {
	m.mu.Lock()
	m.main = nil
	m.mu.Unlock()
}

// StopOverlays stops all overlay voices.
func (m *Mixer) StopOverlays() {
	m.mu.Lock()
	m.overlays = nil
	m.mu.Unlock()
}

// Stop stops everything.
func (m *Mixer) Stop() {
	m.StopMain()
	m.StopOverlays()
}

// IsPlaying reports whether any voice is active.
func (m *Mixer) IsPlaying() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.main != nil && m.main.pos < len(m.main.pcm) {
		return true
	}
	for _, v := range m.overlays {
		if v.pos < len(v.pcm) {
			return true
		}
	}
	return false
}

// Read fills p with the mixed samples (clamped, volume applied).
// It implements io.Reader: the ALSA output stream reads float32 LE bytes.
func (m *Mixer) Read(p []byte) (int, error) {
	n := len(p) / 4 // float32 samples
	if n <= 0 {
		return 0, nil
	}

	m.mu.Lock()
	volume := float64(m.volume)
	main := m.main
	overlays := m.overlays
	m.mu.Unlock()

	buf := make([]float32, n)
	tmp := make([]float32, n)

	for i := range buf {
		buf[i] = 0
	}
	if main != nil {
		k := main.read(tmp)
		for i := 0; i < k; i++ {
			buf[i] += tmp[i]
		}
	}
	for _, v := range overlays {
		k := v.read(tmp)
		for i := 0; i < k; i++ {
			buf[i] += tmp[i]
		}
	}
	fv := float32(volume)
	for i := range buf {
		buf[i] = clampFloat(buf[i] * fv)
	}

	for i, v := range buf {
		binary.LittleEndian.PutUint32(p[4*i:], math.Float32bits(v))
	}
	return n * 4, nil
}

// WaitDone blocks until all voices finished. Used by PlayFile.
// It marks voices finished (advancing their position), so it works even if
// no stream consumes the mixer.
func (m *Mixer) WaitDone() {
	for {
		m.mu.Lock()
		main := m.main
		overlays := make([]*voice, len(m.overlays))
		copy(overlays, m.overlays)
		m.mu.Unlock()

		if main != nil {
			main.skipAll()
		}
		for _, v := range overlays {
			v.skipAll()
		}
		if main == nil && len(overlays) == 0 {
			return
		}
		// wait until the voices report finished (they may have been
		// consumed by the stream concurrently)
		if main != nil && !main.finished() {
			select {
			case <-main.done:
			case <-time.After(50 * time.Millisecond):
			}
			continue
		}
		allDone := true
		for _, v := range overlays {
			if !v.finished() {
				select {
				case <-v.done:
				case <-time.After(50 * time.Millisecond):
				}
				allDone = false
			}
		}
		if allDone {
			return
		}
	}
}

// skipAll advances the voice to its end, closing done if needed.
func (v *voice) skipAll() {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.pos < len(v.pcm) {
		v.pos = len(v.pcm)
		close(v.done)
	}
}

// finished reports whether the voice has been fully read.
func (v *voice) finished() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.pos >= len(v.pcm)
}