package sound

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestMixerMainModal(t *testing.T) {
	m := NewMixer(22050)
	m.PlayMain([]float32{0.5, 0.5, 0.5})
	m.PlayMain([]float32{0.2}) // replaces previous main

	if !m.IsPlaying() {
		t.Fatal("expected playing after PlayMain")
	}
	// Simulate the output stream consuming the mixer until it ends.
	buf := make([]byte, 4)
	for i := 0; i < 10; i++ {
		if n, err := m.Read(buf); err != nil || n == 0 {
			break
		}
	}
	m.WaitDone()
	if m.IsPlaying() {
		t.Fatal("expected not playing after WaitDone")
	}
}

func TestMixerOverlayLimit(t *testing.T) {
	m := NewMixer(22050)
	for i := 0; i < maxOverlay+2; i++ {
		m.PlayOverlay([]float32{0.1})
	}
	m.mu.RLock()
	n := len(m.overlays)
	m.mu.RUnlock()
	if n != maxOverlay {
		t.Fatalf("overlays=%d want=%d", n, maxOverlay)
	}
}

func TestMixerVolumeApplies(t *testing.T) {
	m := NewMixer(22050)
	m.SetVolume(0.5)
	m.PlayMain([]float32{1.0})

	buf := make([]byte, 4)
	if _, err := m.Read(buf); err != nil {
		t.Fatal(err)
	}
	got := math.Float32frombits(binary.LittleEndian.Uint32(buf))
	if got < 0.49 || got > 0.51 {
		t.Fatalf("volume not applied: got=%v want~0.5", got)
	}
}

func TestMixerClamp(t *testing.T) {
	m := NewMixer(22050)
	m.PlayMain([]float32{0.8})
	m.PlayOverlay([]float32{0.8})

	buf := make([]byte, 4)
	m.Read(buf)
	got := math.Float32frombits(binary.LittleEndian.Uint32(buf))
	if got > 1.0001 {
		t.Fatalf("not clamped: got=%v", got)
	}
}

func TestMixerStop(t *testing.T) {
	m := NewMixer(22050)
	m.PlayMain([]float32{0.5})
	m.PlayOverlay([]float32{0.5})
	m.Stop()
	if m.IsPlaying() {
		t.Fatal("expected stopped")
	}
}
