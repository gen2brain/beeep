//go:build linux || freebsd || netbsd || openbsd || illumos

package beeep

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"os/exec"
	"strconv"
	"sync/atomic"
)

const maxHintLength = 128*1024 - 1

var imageHintUnsupported atomic.Bool

func notifySend(title, message, icon string, data []byte, urgent bool) error {
	cmd, err := exec.LookPath("notify-send")
	if err != nil {
		return err
	}

	urgency := "normal"
	if urgent {
		urgency = "critical"
	}

	args := []string{title, message, "-a", AppName, "-t", strconv.Itoa(int(timeout.Milliseconds())), "-u", urgency}
	args = args[:len(args):len(args)]

	hinted := false
	if len(data) > 0 && !imageHintUnsupported.Load() {
		if hint, ok := imageDataHint(data); ok {
			if exec.Command(cmd, append(args, "-h", hint)...).Run() == nil {
				return nil
			}
			hinted = true
		}
	}

	if len(data) > 0 {
		icon, err = bytesToFilename(data)
		if err != nil {
			return err
		}
	}

	if err := exec.Command(cmd, append(args, "-i", icon)...).Run(); err != nil {
		return err
	}

	if hinted {
		imageHintUnsupported.Store(true)
	}

	return nil
}

func bytesToNRGBA(data []byte) (*image.NRGBA, error) {
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}

	b := src.Bounds()
	img := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(img, img.Bounds(), src, b.Min, draw.Src)

	return img, nil
}

func imageDataHint(data []byte) (string, bool) {
	img, err := bytesToNRGBA(data)
	if err != nil {
		return "", false
	}

	hint := make([]byte, 0, maxHintLength)
	hint = append(hint, "variant:image-data:("...)
	hint = strconv.AppendInt(hint, int64(img.Rect.Dx()), 10)
	hint = append(hint, ", "...)
	hint = strconv.AppendInt(hint, int64(img.Rect.Dy()), 10)
	hint = append(hint, ", "...)
	hint = strconv.AppendInt(hint, int64(img.Stride), 10)
	hint = append(hint, ", true, 8, 4, [byte "...)

	for i, v := range img.Pix {
		if i > 0 {
			hint = append(hint, ',')
		}
		hint = strconv.AppendUint(hint, uint64(v), 10)

		if len(hint) > maxHintLength-2 {
			return "", false
		}
	}

	hint = append(hint, "])"...)

	return string(hint), true
}
