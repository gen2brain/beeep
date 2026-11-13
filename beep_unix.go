//go:build linux || freebsd || netbsd || openbsd || illumos

package beeep

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

// Constants
const (
	// DefaultFreq - frequency, in Hz, middle A
	DefaultFreq = 440.0
	// DefaultDuration - duration in milliseconds
	DefaultDuration = 200
)

const (
	// linux/input-event-codes.h
	evSnd   = 0x12 // Event type
	sndTone = 0x02 // Sound
)

const (
	toneRate      = 48000
	toneAmplitude = 0.3 * math.MaxInt16
	toneFade      = toneRate / 200
)

type tonePlayer struct {
	env    string
	socket string
	args   []string
}

var tonePlayers = []tonePlayer{
	{"PIPEWIRE_REMOTE", "pipewire-0", []string{"pw-play", "-"}},
	{"PULSE_SERVER", "pulse/native", []string{"paplay"}},
	{"", "", []string{"aplay", "-q", "-"}},
}

// inputEvent represents linux/input.h event structure.
type inputEvent struct {
	Time  syscall.Timeval // time in seconds since the epoch at which event occurred
	Type  uint16          // event type
	Code  uint16          // event code related to the event type
	Value int32           // event value related to the event type
}

// Beep beeps the PC speaker (https://en.wikipedia.org/wiki/PC_speaker).
//
// On Linux it needs permission to access `/dev/input/by-path/platform-pcspkr-event-spkr` file for writing,
// and `pcspkr` module must be loaded. User must be in the correct group, usually `input`.
// Without the PC speaker, the tone is played with `pw-play` or `paplay` when their sound server runs, else with `aplay`.
//
// If none of these works, it will fall back to sending Bell character (https://en.wikipedia.org/wiki/Bell_character).
// For bell character in X11 terminals you can enable a bell with `xset b on`. For console check `setterm` and `--blength` or `--bfreq` options.
//
// On macOS, this plays the system alert sound and will fall back to sending bell character.
//
// On Windows it uses Beep function via syscall.
//
// On the Web it plays the tone with the Web Audio API.
func Beep(freq float64, duration int) error {
	if freq == 0 {
		freq = DefaultFreq
	} else if freq > 20000 {
		freq = 20000
	} else if freq < 0 {
		freq = DefaultFreq
	}

	if duration == 0 {
		duration = DefaultDuration
	}

	if err := speakerBeep(freq, duration); err == nil {
		return nil
	}

	if err := playTone(freq, duration); err == nil {
		return nil
	}

	_, err := os.Stdout.Write([]byte{7})
	if err != nil {
		return fmt.Errorf("beeep: error writing to stdout: %w", err)
	}

	return nil
}

func speakerBeep(freq float64, duration int) error {
	f, err := os.OpenFile("/dev/input/by-path/platform-pcspkr-event-spkr", os.O_WRONLY, 0644)
	if err != nil {
		return err
	}

	defer f.Close()

	ev := inputEvent{}
	ev.Type = evSnd
	ev.Code = sndTone
	ev.Value = int32(freq)

	d := *(*[unsafe.Sizeof(ev)]byte)(unsafe.Pointer(&ev))

	// Start beep
	_, err = f.Write(d[:])
	if err != nil {
		return fmt.Errorf("beeep: error writing to pcspkr: %w", err)
	}

	time.Sleep(time.Duration(duration) * time.Millisecond)

	ev.Value = 0
	d = *(*[unsafe.Sizeof(ev)]byte)(unsafe.Pointer(&ev))

	// Stop beep
	_, err = f.Write(d[:])
	if err != nil {
		return fmt.Errorf("beeep: error writing to pcspkr: %w", err)
	}

	return nil
}

func playTone(freq float64, duration int) error {
	wav := toneWAV(freq, duration)

	err := errors.New("no audio player found")
	for _, player := range tonePlayers {
		if !player.available() {
			continue
		}

		path, lerr := exec.LookPath(player.args[0])
		if lerr != nil {
			continue
		}

		cmd := exec.Command(path, player.args[1:]...)
		cmd.Stdin = bytes.NewReader(wav)
		if err = cmd.Run(); err == nil {
			return nil
		}
	}

	return err
}

func (p tonePlayer) available() bool {
	if p.socket == "" || os.Getenv(p.env) != "" {
		return true
	}

	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		return false
	}

	_, err := os.Stat(filepath.Join(dir, p.socket))

	return err == nil
}

func toneWAV(freq float64, duration int) []byte {
	n := toneRate * duration / 1000
	fade := min(toneFade, n/2)

	wav := make([]byte, 44+2*n)
	copy(wav[0:], "RIFF")
	binary.LittleEndian.PutUint32(wav[4:], uint32(36+2*n))
	copy(wav[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(wav[16:], 16)
	binary.LittleEndian.PutUint16(wav[20:], 1)
	binary.LittleEndian.PutUint16(wav[22:], 1)
	binary.LittleEndian.PutUint32(wav[24:], toneRate)
	binary.LittleEndian.PutUint32(wav[28:], 2*toneRate)
	binary.LittleEndian.PutUint16(wav[32:], 2)
	binary.LittleEndian.PutUint16(wav[34:], 16)
	copy(wav[36:], "data")
	binary.LittleEndian.PutUint32(wav[40:], uint32(2*n))

	for i := 0; i < n; i++ {
		gain := 1.0
		if i < fade {
			gain = float64(i) / float64(fade)
		} else if n-i < fade {
			gain = float64(n-i) / float64(fade)
		}

		v := int16(toneAmplitude * gain * math.Sin(2*math.Pi*freq*float64(i)/toneRate))
		binary.LittleEndian.PutUint16(wav[44+2*i:], uint16(v))
	}

	return wav
}
