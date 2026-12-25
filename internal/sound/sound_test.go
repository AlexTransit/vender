package sound

import (
	"context"
	"reflect"
	"testing"

	config_global "github.com/AlexTransit/vender/internal/config"
	"github.com/AlexTransit/vender/internal/engine"
	sound_config "github.com/AlexTransit/vender/internal/sound/config"
	"github.com/AlexTransit/vender/internal/state"
	"github.com/AlexTransit/vender/log2"
	"github.com/temoto/alive/v2"
)

type soundStateSnapshot struct {
	config  *sound_config.Config
	alive   *alive.Alive
	log     *log2.Log
	mixer   *Mixer
	cache   *pcmCache
	volume  float64
	keyBeep []float32
	moneyIn []float32
}

func snapshotSoundState() soundStateSnapshot {
	return soundStateSnapshot{
		config:  s.config,
		alive:   s.alive,
		log:     s.log,
		mixer:   s.mixer,
		cache:   s.cache,
		volume:  s.volume,
		keyBeep: s.keyBeep,
		moneyIn: s.moneyIn,
	}
}

func restoreSoundState(st soundStateSnapshot) {
	s.config = st.config
	s.alive = st.alive
	s.log = st.log
	s.mixer = st.mixer
	s.cache = st.cache
	s.volume = st.volume
	s.keyBeep = st.keyBeep
	s.moneyIn = st.moneyIn
}

func TestSetVolume(t *testing.T) {
	st := snapshotSoundState()
	t.Cleanup(func() { restoreSoundState(st) })

	SetVolume(15)

	if got := getCurrentVolume(); got != 0.15 {
		t.Fatalf("getCurrentVolume()=%v want=0.15", got)
	}
}

func TestSetDefaultVolume(t *testing.T) {
	st := snapshotSoundState()
	t.Cleanup(func() { restoreSoundState(st) })

	s.config = &sound_config.Config{DefaultVolume: 7}
	SetDefaultVolume()

	if got := getCurrentVolume(); got != 0.07 {
		t.Fatalf("getCurrentVolume()=%v want=0.07", got)
	}
}

func TestSetDefaultVolumeNilConfig(t *testing.T) {
	st := snapshotSoundState()
	t.Cleanup(func() { restoreSoundState(st) })

	s.config = nil
	SetVolume(13)
	SetDefaultVolume()

	if got := getCurrentVolume(); got != 0.13 {
		t.Fatalf("getCurrentVolume()=%v want=0.13", got)
	}
}

func TestTextSpeechEarlyReturn(t *testing.T) {
	st := snapshotSoundState()
	t.Cleanup(func() { restoreSoundState(st) })

	t.Run("nil config", func(t *testing.T) {
		s.config = nil
		TextSpeech("hello")
	})

	t.Run("empty tts exec", func(t *testing.T) {
		s.config = &sound_config.Config{TTSExec: nil}
		TextSpeech("hello")
	})
}

func TestPlayStreamEarlyReturn(t *testing.T) {
	st := snapshotSoundState()
	t.Cleanup(func() { restoreSoundState(st) })

	// во время теста проверяются только ранние выходы overlayPlay,
	// создание реального аудио потока здесь не нужно и не доступно в тестовой среде
	assertNoPanic := func(t *testing.T, fn func()) {
		t.Helper()
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("unexpected panic: %v", r)
			}
		}()
		fn()
	}

	t.Run("nil config", func(t *testing.T) {
		s.config = nil
		s.mixer = nil
		assertNoPanic(t, func() { overlayPlay(&[]float32{0.1}) })
	})

	t.Run("disabled", func(t *testing.T) {
		s.config = &sound_config.Config{Disabled: true}
		s.mixer = NewMixer(22050)
		assertNoPanic(t, func() { overlayPlay(&[]float32{0.1}) })
	})

	t.Run("nil pcm", func(t *testing.T) {
		s.config = &sound_config.Config{}
		s.mixer = NewMixer(22050)
		var empty []float32
		assertNoPanic(t, func() { overlayPlay(&empty) })
	})
}

func TestInitDoesNotMutateTTSExec(t *testing.T) {
	st := snapshotSoundState()
	t.Cleanup(func() { restoreSoundState(st) })

	cfg := &config_global.Config{
		Sound: sound_config.Config{
			Disabled: true,
			TTSExec:  []string{"/bin/echo", "--foo"},
		},
	}
	lg := log2.NewTest(t, log2.LOG_DEBUG)
	g := &state.Global{
		Alive:  alive.NewAlive(),
		Config: cfg,
		Engine: engine.NewEngine(lg),
		Log:    lg,
	}
	ctx := context.WithValue(context.Background(), state.ContextKey, g)

	want := append([]string(nil), cfg.Sound.TTSExec...)

	Init(ctx, false)
	if !reflect.DeepEqual(cfg.Sound.TTSExec, want) {
		t.Fatalf("TTSExec mutated after first Init got=%v want=%v", cfg.Sound.TTSExec, want)
	}

	Init(ctx, false)
	if !reflect.DeepEqual(cfg.Sound.TTSExec, want) {
		t.Fatalf("TTSExec mutated after second Init got=%v want=%v", cfg.Sound.TTSExec, want)
	}
}
