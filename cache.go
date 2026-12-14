package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
)

// Bump when the palette generation or the profile format changes so stale
// caches are ignored
const cacheVersion = 3

func configDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "img2iterm"), nil
}

// Identifies the inputs that produced a profile: the image file and -d
func paletteCacheKey(path string, maxDeviation float64) string {
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("v%d %q %d %d %g", cacheVersion, path, info.ModTime().UnixNano(), info.Size(), maxDeviation)
}

// Returns the saved profile if it was generated from the same inputs. Color
// extraction varies slightly between runs, so reusing it also keeps the
// colors stable
func cachedProfile(key string) ([]byte, bool) {
	if key == "" {
		return nil, false
	}
	dir, err := configDir()
	if err != nil {
		return nil, false
	}
	data, err := os.ReadFile(filepath.Join(dir, "cache"))
	if err != nil {
		return nil, false
	}
	cachedKey, profile, ok := bytes.Cut(data, []byte("\n"))
	if !ok || string(cachedKey) != key {
		return nil, false
	}
	return profile, true
}

func saveCache(key string, profile []byte) error {
	if key == "" {
		return nil
	}
	dir, err := configDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "cache"), append([]byte(key+"\n"), profile...), 0o644)
}
