//go:build !darwin

package main

import (
	"errors"
	"image"
)

func loadThumbnail(path string, maxSize int) (image.Image, error) {
	return nil, errors.New("thumbnail decoding is only supported on macOS")
}
