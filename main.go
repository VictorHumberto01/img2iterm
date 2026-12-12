package main

import (
	"flag"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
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

func adjustColor(c colorful.Color, minL, maxL, minS, maxS *float64) colorful.Color {
	h, s, l := c.Hsl()

	if minL != nil && l < *minL {
		l = *minL
	}
	if maxL != nil && l > *maxL {
		l = *maxL
	}
	if minS != nil && s < *minS {
		s = *minS
	}
	if maxS != nil && s > *maxS {
		s = *maxS
	}

	return colorful.Hsl(h, s, l)
}

func getClosestColor(targetHue float64, colors []colorful.Color) colorful.Color {
	bestColor := colors[0]
	minDist := math.MaxFloat64

	for _, c := range colors {
		h, s, _ := c.Hsl()
		// Hue distance (circular)
		dist := math.Min(math.Abs(h-targetHue), 360-math.Abs(h-targetHue)) / 360.0

		// Prioritize saturation slightly
		weightedDist := dist * (2.0 - s)

		if weightedDist < minDist {
			minDist = weightedDist
			bestColor = c
		}
	}
	return bestColor
}

// Moves the hue up to maxShift degrees toward the target so ANSI colors stay
// distinct on images with few hues
func shiftHue(c colorful.Color, targetHue, maxShift float64) colorful.Color {
	h, s, l := c.Hsl()
	diff := math.Mod(h-targetHue+540, 360) - 180
	step := math.Min(math.Abs(diff), maxShift)
	return colorful.Hsl(math.Mod(h-math.Copysign(step, diff)+360, 360), s, l)
}

func main() {
	var (
		imgPath    = flag.String("i", "", "Input image path")
		outputName = flag.String("o", "", "Output name (for .itermcolors)")
		apply      = flag.Bool("a", true, "Apply colors to current terminal")
		maxShift   = flag.Float64("s", 45, "Max degrees to shift each color toward its standard hue (0 = faithful to the image, 180 = standard hues)")
	)
	flag.Parse()

	if *maxShift < 0 || *maxShift > 180 {
		fmt.Println("Error: -s must be between 0 and 180")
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
			fmt.Println("Usage: img2iterm [-i <image_path>] [-o <output_name>] [-s <0-180>]")
			os.Exit(1)
		}
		*imgPath = path

		// Reuse the saved palette if neither the wallpaper nor the flags changed
		cacheKey = paletteCacheKey(path, *maxShift)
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
	res, err := prominentcolor.KmeansWithAll(8, img, prominentcolor.ArgumentNoCropping, 100, nil)
	if err != nil {
		fmt.Printf("Error extracting colors: %v\n", err)
		os.Exit(1)
	}

	var extracted []colorful.Color
	for _, k := range res {
		c := colorful.Color{
			R: float64(k.Color.R) / 255.0,
			G: float64(k.Color.G) / 255.0,
			B: float64(k.Color.B) / 255.0,
		}
		extracted = append(extracted, c)
	}

	if len(extracted) == 0 {
		fmt.Println("No colors extracted.")
		os.Exit(1)
	}

	// Logic from Python script
	sort.Slice(extracted, func(i, j int) bool {
		_, _, li := extracted[i].Hsl()
		_, _, lj := extracted[j].Hsl()
		return li < lj
	})

	l010 := 0.10
	l090 := 0.90
	l030 := 0.30
	l070 := 0.70
	s050 := 0.50
	s060 := 0.60
	l050 := 0.50

	bg := adjustColor(extracted[0], nil, &l010, nil, nil)
	fg := adjustColor(extracted[len(extracted)-1], &l090, nil, nil, nil)

	ansi := make(map[int]colorful.Color)
	ansi[0] = bg                                             // Black
	ansi[7] = adjustColor(fg, nil, &l070, nil, nil)          // White
	ansi[8] = adjustColor(bg, &l030, nil, nil, nil)          // Bright Black
	ansi[15] = fg                                            // Bright White

	targets := map[int]float64{
		1: 0.0,   // Red
		2: 120.0, // Green
		3: 60.0,  // Yellow
		4: 240.0, // Blue
		5: 300.0, // Magenta
		6: 180.0, // Cyan
	}

	for i, hue := range targets {
		base := shiftHue(getClosestColor(hue, extracted), hue, *maxShift)
		// Normal
		ansi[i] = adjustColor(base, &l050, &l070, &s050, nil)
		// Bright
		ansi[i+8] = adjustColor(base, &l070, &l090, &s060, nil)
	}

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
