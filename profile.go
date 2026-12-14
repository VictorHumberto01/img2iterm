package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/lucasb-eyer/go-colorful"
)

// The profile img2iterm writes. The GUID never changes, so the profile can be
// set as the default and stays selected across updates
const (
	profileName = "img2iterm Wallpaper"
	profileGUID = "A7E325E9-E6B7-42E7-9C6B-933857E7404B"

	// Everything except the colors (font, keys, window...) comes from this
	// profile. If no profile has this name, iTerm2 uses the default profile
	parentProfile = "Default"
)

// iTerm2 watches this folder and reloads every file in it when one changes,
// so sessions using the profile update in place
func profilePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "Application Support", "iTerm2", "DynamicProfiles", "img2iterm.json"), nil
}

// Rounds to 8 bits per channel, the precision terminals use, so the same
// palette always produces the same file
func colorEntry(c colorful.Color) map[string]any {
	round := func(v float64) float64 { return math.Round(v*255) / 255 }
	return map[string]any{
		"Red Component":   round(c.R),
		"Green Component": round(c.G),
		"Blue Component":  round(c.B),
		"Alpha Component": 1,
		"Color Space":     "sRGB",
	}
}

func profileJSON(p palette) ([]byte, error) {
	profile := map[string]any{
		"Name":                        profileName,
		"Guid":                        profileGUID,
		"Dynamic Profile Parent Name": parentProfile,
		// The parent may define separate light and dark colors, which would
		// take precedence over the ones below
		"Use Separate Colors for Light and Dark Mode": false,
		"Background Color":    colorEntry(p.bg),
		"Foreground Color":    colorEntry(p.fg),
		"Bold Color":          colorEntry(p.fg),
		"Cursor Color":        colorEntry(p.fg),
		"Cursor Text Color":   colorEntry(p.bg),
		"Selection Color":     colorEntry(p.bg.BlendRgb(p.ansi[4], 0.35)),
		"Selected Text Color": colorEntry(p.fg),
		"Link Color":          colorEntry(p.ansi[4]),
	}
	for i := 0; i < 16; i++ {
		profile[fmt.Sprintf("Ansi %d Color", i)] = colorEntry(p.ansi[i])
	}

	data, err := json.MarshalIndent(map[string]any{"Profiles": []any{profile}}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// Writes the profile if it differs from the file on disk, since rewriting an
// identical file still makes iTerm2 reload every dynamic profile. Returns
// whether the file changed
func writeProfile(data []byte) (bool, error) {
	path, err := profilePath()
	if err != nil {
		return false, err
	}
	if current, err := os.ReadFile(path); err == nil && bytes.Equal(current, data) {
		return false, nil
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	// Stage the file outside DynamicProfiles: iTerm2 reloads every file in
	// that folder, and a partially written one would block all updates
	dir, err := configDir()
	if err != nil {
		return false, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false, err
	}
	tmp, err := os.CreateTemp(dir, "profile-*.json")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return false, err
	}
	if err := tmp.Close(); err != nil {
		return false, err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return false, err
	}
	return true, os.Rename(tmp.Name(), path)
}
