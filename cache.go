package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Bump when the palette generation changes so stale caches are ignored
const cacheVersion = 2

func configDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "img2iterm"), nil
}

// Identifies the inputs that produced a palette: the image file and the flags
func paletteCacheKey(path string, maxShift float64) string {
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("v%d %q %d %d %g", cacheVersion, path, info.ModTime().UnixNano(), info.Size(), maxShift)
}

// Returns the saved escape sequences if they were generated from the same inputs
func cachedSequences(key string) (string, bool) {
	if key == "" {
		return "", false
	}

	dir, err := configDir()
	if err != nil {
		return "", false
	}

	data, err := os.ReadFile(filepath.Join(dir, "cache"))
	if err != nil {
		return "", false
	}

	cachedKey, sequences, ok := strings.Cut(string(data), "\n")
	if !ok || cachedKey != key {
		return "", false
	}
	return sequences, true
}

// Saves the escape sequences where shell startup files can replay them, and
// remembers which inputs produced them
func saveSequences(sequences, key string) error {
	dir, err := configDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "colors"), []byte(sequences), 0o644); err != nil {
		return err
	}
	if key == "" {
		return nil
	}
	return os.WriteFile(filepath.Join(dir, "cache"), []byte(key+"\n"+sequences), 0o644)
}
