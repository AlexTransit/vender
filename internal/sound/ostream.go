//go:build linux

package sound

// ALSA output stream with automatic card reconnect.
//
// The stream writes mixed S16_LE mono PCM to the sound card. If the card
// disappears (USB error), writes fail; the stream then falls back to the ALSA
// "null" device and keeps consuming the mixer, while a background goroutine
// retries the real device. When the card comes back, the stream switches to it
// automatically - no program restart needed.
//
// S16_LE is used instead of float32 because many cards (e.g. cheap USB audio)
// only support 16-bit PCM; the ALSA "plughw" plugin converts the sample rate
// but not the sample format, so opening such a card with FLOAT_LE fails at
// snd_pcm_hw_params.

import (
	"fmt"
	"math"
	"sync"
	"time"
	"unsafe"
)

const (
	nullDeviceName      = "null"
	reconnectRetryDelay = 2 * time.Second
	// writePeriod frames per write; small for low latency on key sounds.
	writePeriod = 512
)

// OutputStream is a running ALSA playback stream fed by an io.Reader
// (the Mixer). It survives sound card disconnects.
type OutputStream struct {
	mu         sync.Mutex
	src        interface{ Read([]byte) (int, error) }
	sampleRate int // source (mixer) sample rate
	deviceRate int // actual sample rate of the opened device
	channelCnt int

	handle    uintptr
	devName   string
	periodSec uint

	configuredDevices []string

	stopCh   chan struct{}
	stopped  bool
	writeErr error

	// logf is used to report reconnect events; may be nil.
	logf func(format string, args ...any)
}

// NewOutputStream creates a stream reading from src and starts writing to ALSA.
// devices is the list of device names to try (see deviceCandidates).
// sampleRate is the rate of the source (mixer) samples; the stream resamples
// them to the rate actually supported by the device (usually 48000).
func NewOutputStream(src interface{ Read([]byte) (int, error) }, sampleRate int, devices []string, logf func(string, ...any)) (*OutputStream, error) {
	if err := loadALSA(); err != nil {
		return nil, err
	}
	o := &OutputStream{
		src:               src,
		sampleRate:        sampleRate,
		channelCnt:        1,
		configuredDevices: devices,
		stopCh:            make(chan struct{}),
		logf:              logf,
	}
	if err := o.openFirstDevice(); err != nil {
		return nil, err
	}
	if o.sampleRate != o.deviceRate {
		o.logf("sound: resampling %d Hz source to device rate %d Hz", o.sampleRate, o.deviceRate)
	}
	go o.run()
	return o, nil
}

func (o *OutputStream) openFirstDevice() error {
	var lastErr error
	for _, name := range o.configuredDevices {
		handle, err := o.openDevice(name)
		if err != nil {
			lastErr = err
			continue
		}
		o.handle = handle
		o.devName = name
		return nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("sound: no ALSA device available")
	}
	return lastErr
}

func (o *OutputStream) openDevice(name string) (uintptr, error) {
	var handle uintptr
	if snd_pcm_open(&handle, name, sndPCMStreamPlayback, 0) < 0 {
		return 0, alsaError("snd_pcm_open "+name, -1)
	}
	if err := o.alsaPCMHwParams(handle); err != nil {
		snd_pcm_close(handle)
		return 0, err
	}
	return handle, nil
}

func (o *OutputStream) alsaPCMHwParams(handle uintptr) error {
	var params uintptr
	if err := snd_pcm_hw_params_malloc(&params); err < 0 {
		return alsaError("snd_pcm_hw_params_malloc", err)
	}
	defer snd_pcm_hw_params_free(params)

	if err := snd_pcm_hw_params_any(handle, params); err < 0 {
		return alsaError("snd_pcm_hw_params_any", err)
	}
	if err := snd_pcm_hw_params_set_access(handle, params, sndPCMAccessRWInterleaved); err < 0 {
		return alsaError("snd_pcm_hw_params_set_access", err)
	}
	if err := snd_pcm_hw_params_set_format(handle, params, sndPCMFormatS16LE); err < 0 {
		return alsaError("snd_pcm_hw_params_set_format", err)
	}
	if err := snd_pcm_hw_params_set_channels(handle, params, uint32(o.channelCnt)); err < 0 {
		return alsaError("snd_pcm_hw_params_set_channels", err)
	}
	if err := snd_pcm_hw_params_set_rate_resample(handle, params, 1); err < 0 {
		return alsaError("snd_pcm_hw_params_set_rate_resample", err)
	}
	sr := uint32(o.sampleRate)
	if err := snd_pcm_hw_params_set_rate_near(handle, params, &sr, nil); err < 0 {
		return alsaError("snd_pcm_hw_params_set_rate_near", err)
	}
	// The device may only support a fixed rate (e.g. USB cards: 48000 only).
	// Accept the rate the device actually uses and resample the source to it.
	o.deviceRate = int(sr)
	bufSize := uint(writePeriod * 2)
	periodSize := uint(writePeriod)
	if err := snd_pcm_hw_params_set_buffer_size_near(handle, params, &bufSize); err < 0 {
		return alsaError("snd_pcm_hw_params_set_buffer_size_near", err)
	}
	if err := snd_pcm_hw_params_set_period_size_near(handle, params, &periodSize, nil); err < 0 {
		return alsaError("snd_pcm_hw_params_set_period_size_near", err)
	}
	o.periodSec = periodSize
	if err := snd_pcm_hw_params(handle, params); err < 0 {
		return alsaError("snd_pcm_hw_params", err)
	}
	return nil
}

// run is the write loop. It reads from src and writes to the device.
// On device failure it falls back to the null device and keeps draining src
// while retrying the real device in the background.
func (o *OutputStream) run() {
	fbuf := make([]float32, writePeriod*o.channelCnt)
	resample := o.sampleRate != o.deviceRate && o.deviceRate > 0
	ratio := float64(o.deviceRate) / float64(o.sampleRate)
	samples := make([]int16, 0, writePeriod*o.channelCnt)
	for {
		select {
		case <-o.stopCh:
			o.closeHandle()
			return
		default:
		}

		// Read returns bytes of float32 samples from the mixer.
		n, err := o.src.Read(bytesOf(fbuf))
		if err != nil {
			o.setWriteErr(err)
			o.closeHandle()
			return
		}
		if n == 0 {
			time.Sleep(time.Millisecond)
			continue
		}
		frames := n / 4 // float32 = 4 bytes
		src := fbuf[:frames]
		samples = samples[:0]
		if resample {
			for i := 0; i < frames; i++ {
				pos := float64(i) * ratio
				j := int(pos)
				frac := float32(pos - float64(j))
				if j+1 < frames {
					samples = append(samples, floatToS16(src[j]*(1-frac)+src[j+1]*frac))
				} else {
					samples = append(samples, floatToS16(src[j]))
				}
			}
		} else {
			for _, v := range src {
				samples = append(samples, floatToS16(v))
			}
		}

		if !o.writeFrame(samples) {
			o.handleDeviceLost()
		}
	}
}

// floatToS16 converts a float32 sample in [-1, 1] to 16-bit PCM.
func floatToS16(v float32) int16 {
	f := clampFloat(v) * 32767
	if f < 0 {
		return int16(math.Round(float64(f)))
	}
	return int16(math.Round(float64(f)))
}

// writeFrame writes one period of S16_LE samples to the current device.
// Returns false if the write failed permanently.
func (o *OutputStream) writeFrame(samples []int16) bool {
	o.mu.Lock()
	handle := o.handle
	o.mu.Unlock()
	if handle == 0 {
		return false
	}
	written := 0
	for written < len(samples) {
		n := snd_pcm_writei(handle, samples[written:], uint(len(samples)-written))
		if n < 0 {
			n = int(snd_pcm_recover(handle, int32(n), 1))
		}
		if n < 0 {
			return false
		}
		written += n
	}
	return true
}

// handleDeviceLost is called when writing to the current device fails.
// It switches to the null device (so the mixer keeps being drained) and
// starts a reconnect goroutine.
func (o *OutputStream) handleDeviceLost() {
	o.mu.Lock()
	if o.stopped {
		o.mu.Unlock()
		return
	}
	if o.devName == nullDeviceName {
		// already on null; nothing to do
		o.mu.Unlock()
		return
	}
	old := o.devName
	o.closeHandleLocked()
	// open null device
	handle, err := o.openDevice(nullDeviceName)
	if err == nil {
		o.handle = handle
		o.devName = nullDeviceName
	}
	o.mu.Unlock()

	o.logf("sound: device %s lost (%v), playing silence via null device", old, err)
	go o.reconnect(old)
}

// reconnect retries the real device until it becomes available.
func (o *OutputStream) reconnect(lostName string) {
	for {
		select {
		case <-o.stopCh:
			return
		case <-time.After(reconnectRetryDelay):
		}

		handle, err := o.openDevice(lostName)
		if err != nil {
			continue
		}

		o.mu.Lock()
		if o.stopped {
			snd_pcm_close(handle)
			o.mu.Unlock()
			return
		}
		o.closeHandleLocked()
		o.handle = handle
		o.devName = lostName
		o.mu.Unlock()

		o.logf("sound: device %s is back, resumed", lostName)
		return
	}
}

func (o *OutputStream) closeHandle() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.closeHandleLocked()
}

func (o *OutputStream) closeHandleLocked() {
	if o.handle != 0 {
		snd_pcm_close(o.handle)
		o.handle = 0
		o.devName = ""
	}
}

func (o *OutputStream) setWriteErr(err error) {
	o.mu.Lock()
	o.writeErr = err
	o.mu.Unlock()
}

// Close stops the stream.
func (o *OutputStream) Close() {
	o.mu.Lock()
	if o.stopped {
		o.mu.Unlock()
		return
	}
	o.stopped = true
	o.mu.Unlock()
	close(o.stopCh)
}

// DeviceName returns the current device name (for logging/tests).
func (o *OutputStream) DeviceName() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.devName
}

// bytesOf reinterprets a float32 slice as bytes without copying.
func bytesOf(f32 []float32) []byte {
	return unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(f32))), len(f32)*4)
}
