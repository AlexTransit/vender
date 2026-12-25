//go:build linux

package sound

// Thin purego bindings to ALSA (libasound) PCM playback, based on
// github.com/ebitengine/oto/v3 driver_alsa_unix.go (Apache-2.0), modified:
//   - device list is configurable (sound.device config option);
//   - when the sound card disappears, the stream keeps running on the ALSA
//     "null" device and returns to the real card automatically once it is
//     back, without restarting the program.

import (
	"fmt"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	sndPCMStreamPlayback             = 0
	sndPCMFormatS16LE                = 2
	sndPCMAccessRWInterleaved        = 3
	sndPCMOpenNonBlock        uint32 = 2 // not used, kept for clarity
)

var (
	snd_strerror                           func(errnum int32) string
	snd_pcm_open                           func(pcm *uintptr, name string, stream int32, mode int32) int32
	snd_pcm_close                          func(pcm uintptr) int32
	snd_pcm_hw_params_malloc               func(ptr *uintptr) int32
	snd_pcm_hw_params_free                 func(obj uintptr)
	snd_pcm_hw_params_any                  func(pcm, params uintptr) int32
	snd_pcm_hw_params_set_access           func(pcm, params uintptr, access uint32) int32
	snd_pcm_hw_params_set_format           func(pcm, params uintptr, format int32) int32
	snd_pcm_hw_params_set_channels         func(pcm, params uintptr, val uint32) int32
	snd_pcm_hw_params_set_rate_resample    func(pcm, params uintptr, val uint32) int32
	snd_pcm_hw_params_set_rate_near        func(pcm, params uintptr, val *uint32, dir *int32) int32
	snd_pcm_hw_params_set_buffer_size_near func(pcm, params uintptr, val *uint) int32
	snd_pcm_hw_params_set_period_size_near func(pcm, params uintptr, val *uint, dir *int32) int32
	snd_pcm_hw_params                      func(pcm, params uintptr) int32
	snd_pcm_writei                         func(pcm uintptr, buf []int16, size uint) int
	snd_pcm_recover                        func(pcm uintptr, err int32, silent int32) int32
	snd_pcm_prepare                        func(pcm uintptr) int32

	snd_device_name_hint      func(card int32, iface string, hints *unsafe.Pointer) int32
	snd_device_name_free_hint func(hints unsafe.Pointer) int32
	snd_device_name_get_hint  func(hint unsafe.Pointer, id string) unsafe.Pointer

	libc_free func(ptr unsafe.Pointer)
)

var alsaLoadMu sync.Once
var alsaLoadErr error

func loadALSA() error {
	alsaLoadMu.Do(func() {
		var handle uintptr
		var err error
		for _, name := range []string{"libasound.so.2", "libasound.so"} {
			handle, err = purego.Dlopen(name, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
			if err == nil {
				break
			}
		}
		if handle == 0 {
			alsaLoadErr = fmt.Errorf("sound: failed to load libasound: %w", err)
			return
		}
		purego.RegisterLibFunc(&snd_strerror, handle, "snd_strerror")
		purego.RegisterLibFunc(&snd_pcm_open, handle, "snd_pcm_open")
		purego.RegisterLibFunc(&snd_pcm_close, handle, "snd_pcm_close")
		purego.RegisterLibFunc(&snd_pcm_hw_params_malloc, handle, "snd_pcm_hw_params_malloc")
		purego.RegisterLibFunc(&snd_pcm_hw_params_free, handle, "snd_pcm_hw_params_free")
		purego.RegisterLibFunc(&snd_pcm_hw_params_any, handle, "snd_pcm_hw_params_any")
		purego.RegisterLibFunc(&snd_pcm_hw_params_set_access, handle, "snd_pcm_hw_params_set_access")
		purego.RegisterLibFunc(&snd_pcm_hw_params_set_format, handle, "snd_pcm_hw_params_set_format")
		purego.RegisterLibFunc(&snd_pcm_hw_params_set_channels, handle, "snd_pcm_hw_params_set_channels")
		purego.RegisterLibFunc(&snd_pcm_hw_params_set_rate_resample, handle, "snd_pcm_hw_params_set_rate_resample")
		purego.RegisterLibFunc(&snd_pcm_hw_params_set_rate_near, handle, "snd_pcm_hw_params_set_rate_near")
		purego.RegisterLibFunc(&snd_pcm_hw_params_set_buffer_size_near, handle, "snd_pcm_hw_params_set_buffer_size_near")
		purego.RegisterLibFunc(&snd_pcm_hw_params_set_period_size_near, handle, "snd_pcm_hw_params_set_period_size_near")
		purego.RegisterLibFunc(&snd_pcm_hw_params, handle, "snd_pcm_hw_params")
		purego.RegisterLibFunc(&snd_pcm_writei, handle, "snd_pcm_writei")
		purego.RegisterLibFunc(&snd_pcm_recover, handle, "snd_pcm_recover")
		purego.RegisterLibFunc(&snd_pcm_prepare, handle, "snd_pcm_prepare")
		purego.RegisterLibFunc(&snd_device_name_hint, handle, "snd_device_name_hint")
		purego.RegisterLibFunc(&snd_device_name_free_hint, handle, "snd_device_name_free_hint")
		purego.RegisterLibFunc(&snd_device_name_get_hint, handle, "snd_device_name_get_hint")
		purego.RegisterLibFunc(&libc_free, handle, "free")
	})
	return alsaLoadErr
}

func alsaError(name string, errno int32) error {
	return fmt.Errorf("sound: ALSA error at %s: %s", name, snd_strerror(errno))
}

// deviceCandidates returns the device list to try: the configured device
// first, then ALSA defaults.
func deviceCandidates(configured string) []string {
	if configured != "" {
		return []string{configured, "default", "plug:default"}
	}

	if err := loadALSA(); err != nil {
		// ALSA is not available; let the stream fail with a proper error later.
		return []string{"default"}
	}

	const getAllDevices = -1
	var hints unsafe.Pointer
	if snd_device_name_hint(getAllDevices, "pcm", &hints) != 0 {
		return []string{"default", "plug:default"}
	}
	defer snd_device_name_free_hint(hints)

	var devices []string
	ptrSize := unsafe.Sizeof(uintptr(0))
	for i := uintptr(0); ; i++ {
		hint := *(*unsafe.Pointer)(unsafe.Pointer(uintptr(hints) + i*ptrSize))
		if hint == nil {
			break
		}
		if hintString(hint, "IOID") == "Input" {
			continue
		}
		name := hintString(hint, "NAME")
		switch name {
		case "", "null", "default":
			continue
		}
		devices = append(devices, name)
		// "plug:hw:..." is not valid ALSA syntax; the correct form is "plughw:...".
		if strings.HasPrefix(name, "hw:") {
			devices = append(devices, "plughw:"+name[3:])
		}
	}
	return append([]string{"default", "plug:default"}, devices...)
}

func hintString(hint unsafe.Pointer, id string) string {
	p := snd_device_name_get_hint(hint, id)
	if p == nil {
		return ""
	}
	s := cString(p)
	libc_free(p)
	return s
}

func cString(p unsafe.Pointer) string {
	if p == nil {
		return ""
	}
	var bs []byte
	for i := uintptr(0); ; i++ {
		b := *(*byte)(unsafe.Pointer(uintptr(p) + i))
		if b == 0 {
			break
		}
		bs = append(bs, b)
	}
	return string(bs)
}

// checkDevicePresent reports whether the given PCM device can be opened.
// Used before playback to detect a disconnected card.
func checkDevicePresent(name string) bool {
	if err := loadALSA(); err != nil {
		return false
	}
	var handle uintptr
	if snd_pcm_open(&handle, name, sndPCMStreamPlayback, 0) < 0 {
		return false
	}
	snd_pcm_close(handle)
	return true
}
