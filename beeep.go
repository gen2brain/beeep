// Package beeep provides a cross-platform library for sending desktop notifications and beeps.
package beeep

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

var (
	// ErrUnsupported is returned when an operating system is not supported.
	ErrUnsupported = fmt.Errorf("beeep: unsupported operating system: %s", runtime.GOOS)
)

// AppName is the name of app.
// This should be the application's formal name, rather than some sort of ID.
var AppName = "DefaultAppName"

// timeout is notification duration (where applicable).
var timeout = time.Second * 5

func pathAbs(path string) string {
	var err error
	var abs string

	if path != "" {
		abs, err = filepath.Abs(path)
		if err != nil {
			abs = path
		}
	}

	return abs
}

func bytesToFilename(data []byte) (string, error) {
	sum := sha256.Sum256(data)
	name := hex.EncodeToString(sum[:]) + ".png"

	var dirs []string
	if dir, err := os.UserCacheDir(); err == nil {
		dirs = append(dirs, dir)
	}
	dirs = append(dirs, os.TempDir())

	var err error
	for _, dir := range dirs {
		var out string
		if out, err = writeIcon(filepath.Join(dir, "beeep"), name, data); err == nil {
			return out, nil
		}
	}

	return "", err
}

func writeIcon(dir, name string, data []byte) (string, error) {
	out := filepath.Join(dir, name)
	if _, err := os.Stat(out); err == nil {
		return out, nil
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}

	tmp, err := os.CreateTemp(dir, "*.tmp")
	if err != nil {
		return "", err
	}

	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), out)
	}
	if err != nil {
		os.Remove(tmp.Name())
		if _, serr := os.Stat(out); serr == nil {
			return out, nil
		}

		return "", err
	}

	return out, nil
}
