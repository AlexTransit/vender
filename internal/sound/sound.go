package sound

// Sound library public API and engine integration.
//
// Sound backend: direct ALSA via purego (internal/sound/alsa.go, ostream.go),
// MP3 decoding via github.com/hajimehoshi/go-mp3, mixing in internal mixer.go.
// No ebiten/oto dependency. Survives USB sound card disconnects: see ostream.go.

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"

	"github.com/AlexTransit/vender/internal/engine"
	sound_config "github.com/AlexTransit/vender/internal/sound/config"
	"github.com/AlexTransit/vender/internal/state"
	"github.com/AlexTransit/vender/log2"
	"github.com/temoto/alive/v2"
)

type Sound struct {
	config   *sound_config.Config
	alive    *alive.Alive
	log      *log2.Log
	mixer    *Mixer
	stream   *OutputStream
	cache    *pcmCache
	volumeMu sync.RWMutex
	volume   float64
	keyBeep  []float32
	moneyIn  []float32
}

var (
	s           Sound
	sysProcAttr *syscall.SysProcAttr
)

func Init(ctx context.Context, startingVMC bool) {
	g := state.GetGlobal(ctx)
	s.config = &g.Config.Sound
	s.alive = g.Alive
	s.mixer = NewMixer(s.config.SampleRate)
	s.cache = newPCMCache(s.config.SampleRate)
	g.Engine.RegisterNewFuncAgr("sound(?)", func(ctx context.Context, arg engine.Arg) error {
		_ = PlayFileNoWait(arg.(string))
		return nil
	})

	g.Engine.RegisterNewFuncAgr("play(?)", func(ctx context.Context, arg engine.Arg) error {
		PlayFile(arg.(string))
		return nil
	})

	g.Engine.RegisterNewFuncAgr("speech(?)", func(ctx context.Context, arg engine.Arg) error {
		TextSpeech(arg.(string))
		return nil
	})

	g.Engine.RegisterNewFuncAgr("sound.volume(?)", func(ctx context.Context, arg engine.Arg) error { SetVolume(arg.(int16)); return nil })

	g.Engine.RegisterNewFunc("sound.volume.default", func(ctx context.Context) error { SetDefaultVolume(); return nil })

	if s.config.Disabled {
		return
	}
	s.log = g.Log
	SetDefaultVolume()

	// Start the output stream. If the card is not available yet, the stream
	// still starts (it will fall back to null and retry in background).
	if err := startStream(); err != nil {
		s.log.Errorf("sound: stream start error: %v", err)
	}

	if startingVMC {
		go func() {
			s.prepareSound("keyBeep", &s.keyBeep, s.config.KeyBeep)
			s.prepareSound("moneyIn", &s.moneyIn, s.config.MoneyIn)
		}()
	}
}

// startStream creates the ALSA output stream fed by the mixer.
func startStream() error {
	devices := deviceCandidates(s.config.Device)
	stream, err := NewOutputStream(s.mixer, s.config.SampleRate, devices, s.logf)
	if err != nil {
		return err
	}
	s.stream = stream
	s.logf("sound: output device=%s", stream.DeviceName())
	return nil
}

func (s *Sound) logf(format string, args ...any) {
	if s.log != nil {
		s.log.Infof(format, args...)
	}
}

func PlayKeyBeep() { overlayPlay(&s.keyBeep) }
func PlayMoneyIn() { overlayPlay(&s.moneyIn) }

func overlayPlay(pcm *[]float32) {
	if s.config == nil || s.config.Disabled || *pcm == nil {
		return
	}
	s.mixer.PlayOverlay(*pcm)
}

func SetVolume(v int16) {
	s.volumeMu.Lock()
	s.volume = float64(v) / 100
	s.volumeMu.Unlock()
	if s.mixer != nil {
		s.mixer.SetVolume(s.volume)
	}
}

// set volume from config
func SetDefaultVolume() {
	if s.config == nil {
		return
	}
	SetVolume(s.config.DefaultVolume)
}

func getCurrentVolume() float64 {
	s.volumeMu.RLock()
	v := s.volume
	s.volumeMu.RUnlock()
	return v
}

func TextSpeech(tts string) {
	if s.config == nil || s.config.Disabled || len(s.config.TTSExec) == 0 || s.config.TTSExec[0] == "" {
		return
	}
	stdout := bytes.NewBuffer(nil)
	stdin := strings.NewReader(tts)
	stderr := bytes.NewBuffer(nil)
	ttsArgs := append([]string{}, s.config.TTSExec[1:]...)
	hasOutputRaw := slices.Contains(ttsArgs, "--output_raw")
	if !hasOutputRaw {
		ttsArgs = append(ttsArgs, "--output_raw")
	}
	cmd := exec.Command(s.config.TTSExec[0], ttsArgs...)
	cmd.Dir = filepath.Dir(s.config.TTSExec[0])
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.SysProcAttr = sysProcAttr
	if err := cmd.Run(); err != nil {
		s.log.Errf("speech(%s) error:%v", tts, err)
		return
	}
	pcm, err := ttsOutputToMonoPCM(stdout.Bytes())
	if err != nil {
		s.log.Errf("speech(%s) decode error: %v", tts, err)
		return
	}
	s.mixer.PlayOverlay(pcm)
}

// ttsOutputToMonoPCM converts TTS raw output (16-bit LE mono or stereo PCM
// at the configured sample rate) to mono float32.
func ttsOutputToMonoPCM(raw []byte) ([]float32, error) {
	if len(raw) < 2 {
		return nil, errors.New("tts: empty output")
	}
	// TTS (piper --output_raw) outputs 16-bit LE mono PCM.
	n := len(raw) / 2
	out := make([]float32, n)
	for i := 0; i < n; i++ {
		v := int16(raw[2*i]) | int16(raw[2*i+1])<<8
		out[i] = float32(v) / 32768
	}
	return out, nil
}

func PlayFile(file string) {
	s.alive.Add(1)
	if err := PlayFileNoWait(file); err == nil {
		s.mixer.WaitDone()
	}
	s.alive.Done()
}

func PlayFileNoWait(file string) error {
	if err := playMP3controlled(file); err != nil {
		s.log.Errorf(" play file error(%v)", err)
		return err
	}
	return nil
}

func Stop() {
	s.mixer.Stop()
}

// playMP3controlled plays file as the main (modal) sound,
// stopping any previous main playback.
func playMP3controlled(file string) (err error) {
	if s.config == nil || s.config.Disabled {
		return nil
	}
	if file == "" {
		return errors.New("play imposible")
	}

	pcm, err := s.loadMainPCM(file)
	if err != nil {
		return err
	}
	s.mixer.PlayMain(pcm)
	s.log.Infof("play %s", file)
	return nil
}

// loadMainPCM loads and caches the MP3 for main playback.
func (s *Sound) loadMainPCM(file string) ([]float32, error) {
	key := "main:" + file
	if pcm, ok := s.cache.get(key); ok {
		return pcm, nil
	}
	path := s.config.Folder + file
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	pcm, fileRate, err := mp3ReaderToMonoPCMPath(path)
	if err != nil {
		return nil, err
	}
	if fileRate > 0 && fileRate != s.config.SampleRate {
		pcm = resampleTo(pcm, fileRate, s.config.SampleRate)
	}
	s.cache.put(key, pcm)
	return pcm, nil
}

func (ss *Sound) prepareSound(name string, dst *[]float32, file string) {
	if file == "" {
		return
	}
	pcm, fileRate, err := mp3ReaderToMonoPCMPath(s.config.Folder + file)
	if err != nil {
		s.log.Errorf("load sound %s (%+v)", name, err)
		return
	}
	if fileRate > 0 && fileRate != s.config.SampleRate {
		pcm = resampleTo(pcm, fileRate, s.config.SampleRate)
	}
	*dst = pcm
}
