//go:build darwin

package main

import (
	"errors"
	"image"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	kCFNumberSInt32Type            = 3
	kCGImageAlphaPremultipliedLast = 1
	kCGBitmapByteOrder32Big        = 4 << 12
)

type cgRect struct {
	X, Y, Width, Height float64
}

var (
	imageIOOnce sync.Once
	imageIOErr  error

	cfRelease                               func(ref uintptr)
	cfURLCreateFromFileSystemRepresentation func(alloc uintptr, path *byte, length int, isDir bool) uintptr
	cfNumberCreate                          func(alloc uintptr, numberType int, value unsafe.Pointer) uintptr
	cfDictionaryCreate                      func(alloc uintptr, keys, values *uintptr, count int, keyCallbacks, valueCallbacks uintptr) uintptr
	cgImageSourceCreateWithURL              func(url, options uintptr) uintptr
	cgImageSourceCreateThumbnailAtIndex     func(src uintptr, index int, options uintptr) uintptr
	cgImageGetWidth                         func(img uintptr) int
	cgImageGetHeight                        func(img uintptr) int
	cgColorSpaceCreateWithName              func(name uintptr) uintptr
	cgBitmapContextCreate                   func(data unsafe.Pointer, width, height, bitsPerComponent, bytesPerRow int, space uintptr, bitmapInfo uint32) uintptr
	cgContextDrawImage                      func(ctx uintptr, rect cgRect, img uintptr)

	cfBooleanTrue, cfKeyCallbacks, cfValueCallbacks             uintptr
	thumbFromImageAlways, thumbWithTransform, thumbMaxPixelSize uintptr
	colorSpaceSRGB                                              uintptr
)

func loadImageIO() error {
	imageIOOnce.Do(func() {
		libs := map[string]uintptr{}
		for _, name := range []string{"CoreFoundation", "CoreGraphics", "ImageIO"} {
			lib, err := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
			if err != nil {
				imageIOErr = err
				return
			}
			libs[name] = lib
		}
		cf, cg, io := libs["CoreFoundation"], libs["CoreGraphics"], libs["ImageIO"]

		purego.RegisterLibFunc(&cfRelease, cf, "CFRelease")
		purego.RegisterLibFunc(&cfURLCreateFromFileSystemRepresentation, cf, "CFURLCreateFromFileSystemRepresentation")
		purego.RegisterLibFunc(&cfNumberCreate, cf, "CFNumberCreate")
		purego.RegisterLibFunc(&cfDictionaryCreate, cf, "CFDictionaryCreate")
		purego.RegisterLibFunc(&cgImageSourceCreateWithURL, io, "CGImageSourceCreateWithURL")
		purego.RegisterLibFunc(&cgImageSourceCreateThumbnailAtIndex, io, "CGImageSourceCreateThumbnailAtIndex")
		purego.RegisterLibFunc(&cgImageGetWidth, cg, "CGImageGetWidth")
		purego.RegisterLibFunc(&cgImageGetHeight, cg, "CGImageGetHeight")
		purego.RegisterLibFunc(&cgColorSpaceCreateWithName, cg, "CGColorSpaceCreateWithName")
		purego.RegisterLibFunc(&cgBitmapContextCreate, cg, "CGBitmapContextCreate")
		purego.RegisterLibFunc(&cgContextDrawImage, cg, "CGContextDrawImage")

		// Callback structs are used by address, constants by the value they hold
		symbols := []struct {
			lib   uintptr
			name  string
			dst   *uintptr
			deref bool
		}{
			{cf, "kCFBooleanTrue", &cfBooleanTrue, true},
			{cf, "kCFTypeDictionaryKeyCallBacks", &cfKeyCallbacks, false},
			{cf, "kCFTypeDictionaryValueCallBacks", &cfValueCallbacks, false},
			{io, "kCGImageSourceCreateThumbnailFromImageAlways", &thumbFromImageAlways, true},
			{io, "kCGImageSourceCreateThumbnailWithTransform", &thumbWithTransform, true},
			{io, "kCGImageSourceThumbnailMaxPixelSize", &thumbMaxPixelSize, true},
			{cg, "kCGColorSpaceSRGB", &colorSpaceSRGB, true},
		}
		for _, s := range symbols {
			addr, err := purego.Dlsym(s.lib, s.name)
			if err != nil {
				imageIOErr = err
				return
			}
			if s.deref {
				addr = **(**uintptr)(unsafe.Pointer(&addr))
			}
			*s.dst = addr
		}
	})
	return imageIOErr
}

// Decodes the image already downscaled using ImageIO, which is much faster
// than decoding it at full size with the Go decoders, especially for HEIC
func loadThumbnail(path string, maxSize int) (image.Image, error) {
	if err := loadImageIO(); err != nil {
		return nil, err
	}

	p := []byte(path)
	url := cfURLCreateFromFileSystemRepresentation(0, &p[0], len(p), false)
	if url == 0 {
		return nil, errors.New("invalid path")
	}
	defer cfRelease(url)

	src := cgImageSourceCreateWithURL(url, 0)
	if src == 0 {
		return nil, errors.New("cannot open image")
	}
	defer cfRelease(src)

	size := int32(maxSize)
	sizeNumber := cfNumberCreate(0, kCFNumberSInt32Type, unsafe.Pointer(&size))
	defer cfRelease(sizeNumber)

	keys := []uintptr{thumbFromImageAlways, thumbWithTransform, thumbMaxPixelSize}
	values := []uintptr{cfBooleanTrue, cfBooleanTrue, sizeNumber}
	options := cfDictionaryCreate(0, &keys[0], &values[0], len(keys), cfKeyCallbacks, cfValueCallbacks)
	defer cfRelease(options)

	thumb := cgImageSourceCreateThumbnailAtIndex(src, 0, options)
	if thumb == 0 {
		return nil, errors.New("cannot decode image")
	}
	defer cfRelease(thumb)

	width, height := cgImageGetWidth(thumb), cgImageGetHeight(thumb)
	img := image.NewRGBA(image.Rect(0, 0, width, height))

	space := cgColorSpaceCreateWithName(colorSpaceSRGB)
	defer cfRelease(space)

	ctx := cgBitmapContextCreate(unsafe.Pointer(&img.Pix[0]), width, height, 8, img.Stride, space, kCGImageAlphaPremultipliedLast|kCGBitmapByteOrder32Big)
	if ctx == 0 {
		return nil, errors.New("cannot create bitmap context")
	}
	defer cfRelease(ctx)

	cgContextDrawImage(ctx, cgRect{Width: float64(width), Height: float64(height)}, thumb)
	runtime.KeepAlive(img)
	return img, nil
}
