// Command soundtest opens an ALSA output stream on a given device and plays
// a test tone. Used to verify sound output on real hardware.
//
// Usage: go run ./internal/sound/cmd_soundtest -device plughw:2,0 -rate 22050 -sec 2
package main

import (
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"time"

	"github.com/AlexTransit/vender/internal/sound"
)

func main() {
	device := flag.String("device", "plughw:2,0", "ALSA device name")
	rate := flag.Int("rate", 22050, "source sample rate")
	sec := flag.Float64("sec", 2, "seconds of tone to play")
	flag.Parse()

	m := sound.NewMixer(*rate)
	devices := []string{*device, "default"}
	stream, err := sound.NewOutputStream(m, *rate, devices, func(f string, a ...any) {
		log.Printf(f, a...)
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "soundtest: stream start error:", err)
		os.Exit(1)
	}
	fmt.Printf("soundtest: device=%s rate=%d\n", stream.DeviceName(), *rate)

	n := int(*sec * float64(*rate))
	pcm := make([]float32, n)
	for i := range pcm {
		t := float64(i) / float64(*rate)
		pcm[i] = float32(0.4 * math.Sin(2*math.Pi*440*t))
	}
	m.PlayMain(pcm)

	time.Sleep(time.Duration(*sec*float64(time.Second)) + 500*time.Millisecond)
	stream.Close()
	fmt.Println("soundtest: done")
}
