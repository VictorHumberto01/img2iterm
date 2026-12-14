package main

import (
	"flag"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"

	"github.com/EdlinOrg/prominentcolor"
	_ "github.com/gen2brain/heic"
	"github.com/lucasb-eyer/go-colorful"
	"github.com/nfnt/resize"
)

const usage = `img2iterm keeps an iTerm2 profile colored after your wallpaper.

Usage:
  img2iterm [-i <image>] [-d <0-180>]   write the "img2iterm Wallpaper" profile
  img2iterm -watch [-d <0-180>]         keep it in sync until iTerm2 quits

Options:
`

func main() {
	var (
		imgPath      = flag.String("i", "", "Image to take the colors from (default: the current macOS wallpaper)")
		maxDeviation = flag.Float64("d", 90, "Max degrees each color may deviate from its standard hue toward the image's hues, from 0 to 180")
		watch        = flag.Bool("watch", false, "Regenerate the profile whenever the wallpaper changes, until iTerm2 quits")
	)
	flag.Usage = func() {
		fmt.Fprint(os.Stderr, usage)
		flag.PrintDefaults()
	}
	flag.Parse()

	if *maxDeviation < 0 || *maxDeviation > 180 {
		fail("-d must be between 0 and 180")
	}

	if *watch {
		if *imgPath != "" {
			fail("-watch follows the wallpaper and cannot be combined with -i")
		}
		if err := watchWallpaper(*maxDeviation); err != nil {
			fail(err.Error())
		}
		return
	}

	changed, err := update(*imgPath, *maxDeviation)
	if err != nil {
		fail(err.Error())
	}
	path, _ := profilePath()
	if changed {
		fmt.Printf("Updated %s\n", path)
	} else {
		fmt.Printf("%s is up to date\n", path)
	}
}

func fail(message string) {
	fmt.Fprintf(os.Stderr, "img2iterm: %s\n", message)
	os.Exit(1)
}

// Writes the profile for the image, or for the current wallpaper when
// imgPath is empty. The palette is reused from the cache when neither the
// image nor -d changed. Returns whether the profile file changed
func update(imgPath string, maxDeviation float64) (bool, error) {
	if imgPath == "" {
		path, err := currentWallpaper()
		if err != nil {
			return false, fmt.Errorf("detecting wallpaper: %w", err)
		}
		imgPath = path
	}

	key := paletteCacheKey(imgPath, maxDeviation)
	if profile, ok := cachedProfile(key); ok {
		return writeProfile(profile)
	}

	p, err := generatePalette(imgPath, maxDeviation)
	if err != nil {
		return false, err
	}
	profile, err := profileJSON(p)
	if err != nil {
		return false, err
	}
	if err := saveCache(key, profile); err != nil {
		fmt.Fprintf(os.Stderr, "img2iterm: saving cache: %v\n", err)
	}
	return writeProfile(profile)
}

func generatePalette(imgPath string, maxDeviation float64) (palette, error) {
	img, err := loadThumbnail(imgPath, 100)
	if err != nil {
		img, err = decodeImage(imgPath)
		if err != nil {
			return palette{}, fmt.Errorf("loading image: %w", err)
		}
	}

	// Extract dominant colors. The default masks drop dark and light pixels,
	// which discards most of the image for dark wallpapers, so disable them
	res, err := prominentcolor.KmeansWithAll(12, img, prominentcolor.ArgumentNoCropping, 100, nil)
	if err != nil {
		return palette{}, fmt.Errorf("extracting colors: %w", err)
	}

	var swatches []swatch
	var total float64
	for _, k := range res {
		total += float64(k.Cnt)
	}
	for _, k := range res {
		c := colorful.Color{
			R: float64(k.Color.R) / 255.0,
			G: float64(k.Color.G) / 255.0,
			B: float64(k.Color.B) / 255.0,
		}
		swatches = append(swatches, swatch{color: c, weight: float64(k.Cnt) / total})
	}
	if len(swatches) == 0 {
		return palette{}, fmt.Errorf("no colors extracted from %s", imgPath)
	}

	return buildPalette(swatches, maxDeviation), nil
}

// Fallback for platforms and formats ImageIO cannot handle
func decodeImage(path string) (image.Image, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	img, _, err := image.Decode(file)
	if err != nil {
		return nil, err
	}

	// Resize for speed
	return resize.Resize(100, 100, img, resize.Lanczos3), nil
}
