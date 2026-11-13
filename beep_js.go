//go:build js

package beeep

import (
	"errors"
	"syscall/js"
)

var (
	// DefaultFreq - frequency, in Hz, middle A
	DefaultFreq = 440.0
	// DefaultDuration - duration in milliseconds
	DefaultDuration = 200
)

const (
	toneGain = 0.3
	toneFade = 0.005
)

var audioContext js.Value

// Beep beeps the PC speaker (https://en.wikipedia.org/wiki/PC_speaker).
//
// On the Web it plays the tone with the Web Audio API. Browsers allow audio only after a user gesture, like `onclick`.
func Beep(freq float64, duration int) (err error) {
	defer func() {
		e := recover()

		if e == nil {
			return
		}

		if jsErr, ok := e.(js.Error); ok {
			err = jsErr
		} else {
			panic(e)
		}
	}()

	if freq <= 0 {
		freq = DefaultFreq
	} else if freq > 20000 {
		freq = 20000
	}

	if duration <= 0 {
		duration = DefaultDuration
	}

	ctx, err := webAudioContext()
	if err != nil {
		return err
	}

	if ctx.Get("state").String() == "suspended" {
		ctx.Call("resume")
	}

	start := ctx.Get("currentTime").Float()
	end := start + float64(duration)/1000
	fade := min(toneFade, float64(duration)/2000)

	oscillator := ctx.Call("createOscillator")
	oscillator.Get("frequency").Set("value", freq)

	gain := ctx.Call("createGain")
	g := gain.Get("gain")
	g.Call("setValueAtTime", 0, start)
	g.Call("linearRampToValueAtTime", toneGain, start+fade)
	g.Call("setValueAtTime", toneGain, end-fade)
	g.Call("linearRampToValueAtTime", 0, end)

	oscillator.Call("connect", gain)
	gain.Call("connect", ctx.Get("destination"))
	oscillator.Call("start", start)
	oscillator.Call("stop", end)

	return nil
}

func webAudioContext() (js.Value, error) {
	if !audioContext.IsUndefined() {
		return audioContext, nil
	}

	class := js.Global().Get("AudioContext")
	if class.IsUndefined() {
		class = js.Global().Get("webkitAudioContext")
	}
	if class.IsUndefined() {
		return js.Undefined(), errors.New("beeep: Web Audio API is not supported")
	}

	audioContext = class.New()

	return audioContext, nil
}
