package main

import (
	"flag"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/EdlinOrg/prominentcolor"
	_ "github.com/gen2brain/heic"
	"github.com/lucasb-eyer/go-colorful"
	"github.com/nfnt/resize"
)

type ANSIColor struct {
	R, G, B int
}

func (c ANSIColor) Hex() string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

func main() {
	var (
		imgPath      = flag.String("i", "", "Input image path")
		outputName   = flag.String("o", "", "Output name (for .itermcolors)")
		apply        = flag.Bool("a", true, "Apply colors to current terminal")
		maxDeviation = flag.Float64("d", 90, "Max degrees each color may deviate from its standard hue toward the image's hues (0 = standard hues)")
	)
	flag.Parse()

	if *maxDeviation < 0 || *maxDeviation > 180 {
		fmt.Println("Error: -d must be between 0 and 180")
		os.Exit(1)
	}

	// Without -i, use the current wallpaper and remember the result so new
	// shells can restore it
	fromWallpaper := *imgPath == ""
	var cacheKey string
	if fromWallpaper {
		path, err := currentWallpaper()
		if err != nil {
			fmt.Printf("Error detecting wallpaper: %v\n", err)
			fmt.Println("Usage: img2iterm [-i <image_path>] [-o <output_name>] [-d <0-180>]")
			os.Exit(1)
		}
		*imgPath = path

		// Reuse the saved palette if neither the wallpaper nor the flags changed
		cacheKey = paletteCacheKey(path, *maxDeviation)
		if sequences, ok := cachedSequences(cacheKey); ok && *apply && *outputName == "" {
			fmt.Print(sequences)
			if err := saveSequences(sequences, cacheKey); err != nil {
				fmt.Printf("Error saving colors: %v\n", err)
			}
			return
		}
	}

	img, err := loadThumbnail(*imgPath, 100)
	if err != nil {
		img, err = decodeImage(*imgPath)
		if err != nil {
			fmt.Printf("Error loading image: %v\n", err)
			os.Exit(1)
		}
	}

	// Extract dominant colors. The default masks drop dark and light pixels,
	// which discards most of the image for dark wallpapers, so disable them
	res, err := prominentcolor.KmeansWithAll(12, img, prominentcolor.ArgumentNoCropping, 100, nil)
	if err != nil {
		fmt.Printf("Error extracting colors: %v\n", err)
		os.Exit(1)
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
		fmt.Println("No colors extracted.")
		os.Exit(1)
	}

	p := buildPalette(swatches, *maxDeviation)
	bg, fg, ansi := p.bg, p.fg, p.ansi

	if *apply {
		sequences := colorSequences(bg, fg, ansi)
		fmt.Print(sequences)

		if fromWallpaper {
			if err := saveSequences(sequences, cacheKey); err != nil {
				fmt.Printf("Error saving colors: %v\n", err)
			}
		}
	}

	if *outputName != "" || !*apply {
		name := *outputName
		if name == "" {
			name = filepath.Base(*imgPath)
			name = name[:len(name)-len(filepath.Ext(name))]
		}
		
		outputFile := name + ".itermcolors"
		err := saveItermColors(outputFile, bg, fg, ansi)
		if err != nil {
			fmt.Printf("Error saving .itermcolors: %v\n", err)
		} else {
			fmt.Printf("Saved to %s\n", outputFile)
		}
	}
}

func saveItermColors(path string, bg, fg colorful.Color, ansi map[int]colorful.Color) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	fmt.Fprintln(f, `<?xml version="1.0" encoding="UTF-8"?>`)
	fmt.Fprintln(f, `<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">`)
	fmt.Fprintln(f, `<plist version="1.0">`)
	fmt.Fprintln(f, `<dict>`)

	writeColor := func(name string, c colorful.Color) {
		fmt.Fprintf(f, "    <key>%s</key>\n", name)
		fmt.Fprintln(f, "    <dict>")
		fmt.Fprintf(f, "        <key>Blue Component</key>\n        <real>%f</real>\n", c.B)
		fmt.Fprintf(f, "        <key>Green Component</key>\n        <real>%f</real>\n", c.G)
		fmt.Fprintf(f, "        <key>Red Component</key>\n        <real>%f</real>\n", c.R)
		fmt.Fprintln(f, "        <key>Color Space</key>\n        <string>sRGB</string>")
		fmt.Fprintln(f, "    </dict>")
	}

	writeColor("Background Color", bg)
	writeColor("Foreground Color", fg)
	writeColor("Cursor Color", fg)
	writeColor("Selected Text Color", bg)
	writeColor("Selection Color", fg)

	for i := 0; i < 16; i++ {
		writeColor(fmt.Sprintf("Ansi %d Color", i), ansi[i])
	}

	fmt.Fprintln(f, `</dict>`)
	fmt.Fprintln(f, `</plist>`)
	return nil
}

func colorSequences(bg, fg colorful.Color, ansi map[int]colorful.Color) string {
	var sb strings.Builder

	// Standard ANSI escape sequences to set terminal colors
	// \033]4;{index};{color}\a
	for i := 0; i < 16; i++ {
		c := ansi[i]
		fmt.Fprintf(&sb, "\033]4;%d;%s\033\\", i, c.Hex())
	}

	// Background, Foreground, Cursor
	fmt.Fprintf(&sb, "\033]10;%s\033\\", fg.Hex())
	fmt.Fprintf(&sb, "\033]11;%s\033\\", bg.Hex())
	fmt.Fprintf(&sb, "\033]12;%s\033\\", fg.Hex())
	return sb.String()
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
