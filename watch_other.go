//go:build !darwin

package main

import "errors"

func watchWallpaper(maxDeviation float64) error {
	return errors.New("-watch is only supported on macOS")
}
