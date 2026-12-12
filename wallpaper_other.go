//go:build !darwin

package main

import "errors"

func currentWallpaper() (string, error) {
	return "", errors.New("wallpaper detection is only supported on macOS")
}
