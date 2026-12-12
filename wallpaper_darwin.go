//go:build darwin

package main

import (
	"errors"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// Returns the desktop picture of the main display. Uses NSWorkspace instead
// of AppleScript so no Automation permission is required
func currentWallpaper() (string, error) {
	if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
		return "", err
	}

	workspace := objc.ID(objc.GetClass("NSWorkspace")).Send(objc.RegisterName("sharedWorkspace"))
	screen := objc.ID(objc.GetClass("NSScreen")).Send(objc.RegisterName("mainScreen"))
	if screen == 0 {
		return "", errors.New("no display found")
	}

	url := workspace.Send(objc.RegisterName("desktopImageURLForScreen:"), screen)
	if url == 0 {
		return "", errors.New("no desktop picture set")
	}

	path := objc.Send[string](url.Send(objc.RegisterName("path")), objc.RegisterName("UTF8String"))
	if path == "" {
		return "", errors.New("desktop picture is not a local file")
	}
	return path, nil
}
