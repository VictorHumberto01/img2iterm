package main

import (
	"math"
	"sort"

	"github.com/lucasb-eyer/go-colorful"
)

// A color extracted from the image and the share of pixels it covers
type swatch struct {
	color  colorful.Color
	weight float64
}

// Standard OKLCH hues of the six chromatic ANSI colors, by ANSI index
var standardHues = map[int]float64{
	1: 25,  // Red
	2: 145, // Green
	3: 90,  // Yellow
	4: 255, // Blue
	5: 330, // Magenta
	6: 200, // Cyan
}

const (
	// Swatches with less chroma than this are treated as grays
	minAccentChroma = 0.04

	// Chroma range of the chromatic colors; the image decides where in it
	// the palette falls, so muted images stay muted and vivid ones do not
	// turn neon
	minChroma = 0.08
	maxChroma = 0.18

	// Perceptual lightness of normal colors, the same for every hue so all of
	// them read equally well on the background; bright colors are lighter
	normalLightness = 0.72
	brightOffset    = 0.10

	// Minimum OKLab distance between any two chromatic colors
	minColorDistance = 0.075

	// Neighboring colors around the hue circle may alternate lightness by up
	// to this much each way, so they can share similar hues and follow the
	// image more closely while staying distinguishable
	maxLightnessOffset = 0.05

	minTextContrast    = 4.5
	minCommentContrast = 3.0
)

type palette struct {
	bg, fg colorful.Color
	ansi   map[int]colorful.Color
}

// Signed shortest distance from hue a to hue b, in degrees
func hueDiff(a, b float64) float64 {
	return math.Mod(b-a+540, 360) - 180
}

// Highest chroma that fits in sRGB at the given lightness and hue
func maxChromaAt(l, h float64) float64 {
	lo, hi := 0.0, 0.4
	for i := 0; i < 20; i++ {
		mid := (lo + hi) / 2
		if colorful.OkLch(l, mid, h).IsValid() {
			lo = mid
		} else {
			hi = mid
		}
	}
	return lo
}

// Builds an OKLCH color, reducing chroma until it fits in sRGB
func inGamut(l, c, h float64) colorful.Color {
	return colorful.OkLch(l, math.Min(c, maxChromaAt(l, h)), h).Clamped()
}

func relativeLuminance(c colorful.Color) float64 {
	r, g, b := c.LinearRgb()
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func contrastRatio(a, b colorful.Color) float64 {
	la, lb := relativeLuminance(a), relativeLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// Raises the lightness until the color reaches the contrast against bg
func withContrast(l, c, h float64, bg colorful.Color, min float64) colorful.Color {
	col := inGamut(l, c, h)
	for contrastRatio(col, bg) < min && l < 1 {
		l += 0.01
		col = inGamut(l, c, h)
	}
	return col
}

func clamp(v, lo, hi float64) float64 {
	return math.Max(lo, math.Min(hi, v))
}

func buildPalette(swatches []swatch, maxDeviation float64) palette {
	type lch struct{ l, c, h, weight float64 }
	var all, accents []lch
	for _, s := range swatches {
		l, c, h := s.color.OkLch()
		all = append(all, lch{l, c, h, s.weight})
		if c >= minAccentChroma {
			accents = append(accents, lch{l, c, h, s.weight})
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].l < all[j].l })

	// Background: the darkest color that covers a meaningful part of the
	// image, darkened and desaturated so text stays readable
	dark := all[0]
	for _, s := range all {
		if s.weight >= 0.03 {
			dark = s
			break
		}
	}
	bgL, bgC := clamp(dark.l, 0.13, 0.20), math.Min(dark.c, 0.03)
	bg := inGamut(bgL, bgC, dark.h)

	// Foreground: the lightest color, nearly white
	light := all[len(all)-1]
	fgC := math.Min(light.c, 0.03)
	fg := inGamut(0.93, fgC, light.h)

	p := palette{bg: bg, fg: fg, ansi: map[int]colorful.Color{}}
	p.ansi[0] = inGamut(bgL+0.07, bgC, dark.h)
	p.ansi[7] = inGamut(0.82, fgC, light.h)
	p.ansi[8] = withContrast(bgL+0.25, math.Min(bgC+0.01, 0.04), dark.h, bg, minCommentContrast)
	p.ansi[15] = fg

	// How vivid the image is, from 0 to 1. Chroma is measured relative to the
	// most each color could have, since dark colors cannot be very chromatic,
	// and vivid colors weigh more so small bright accents still count. The
	// floor keeps faint tints in near-black or near-white areas from counting
	// as vivid
	saturation := func(a lch) float64 {
		return clamp(a.c/math.Max(maxChromaAt(a.l, a.h), 0.12), 0, 1)
	}
	var vividness, total float64
	for _, a := range all {
		s := saturation(a)
		vividness += s * (s + 0.25) * a.weight
		total += (s + 0.25) * a.weight
	}
	vividness /= total
	paletteC := minChroma + vividness*(maxChroma-minChroma)

	// Each color takes the hue of the nearest accent, but never deviates more
	// than maxDeviation degrees from its standard hue
	hues := map[int]float64{}
	chromas := map[int]float64{}
	for i, target := range standardHues {
		hues[i], chromas[i] = target, paletteC
		bestDist := math.MaxFloat64
		for _, a := range accents {
			d := hueDiff(target, a.h)
			if math.Abs(d) >= bestDist {
				continue
			}
			bestDist = math.Abs(d)
			hues[i] = target + clamp(d, -maxDeviation, maxDeviation)
			if math.Abs(d) <= maxDeviation && vividness > 0 {
				chromas[i] = paletteC * clamp(saturation(a)/vividness, 0.8, 1.2)
			} else {
				chromas[i] = paletteC
			}
		}
	}
	lowestC := maxChroma
	for i := range chromas {
		chromas[i] = clamp(chromas[i], minChroma, maxChroma)
		lowestC = math.Min(lowestC, chromas[i])
	}

	// Colors two steps apart around the circle share the same lightness, so
	// together their two gaps must provide the whole distance. Neighbors then
	// need half that gap and make up the rest with lightness
	pairGap := 2 * math.Asin(math.Min(1, minColorDistance/(2*lowestC))) * 180 / math.Pi
	separateHues(hues, math.Min(pairGap/2, 58))
	lights := alternateLightness(hues, chromas)

	for i := range standardHues {
		h, c, l := math.Mod(hues[i]+360, 360), chromas[i], lights[i]
		p.ansi[i] = withContrast(l, c, h, bg, minTextContrast)
		p.ansi[i+8] = withContrast(math.Min(l+brightOffset, 0.9), c*0.9, h, bg, minTextContrast)
	}
	return p
}

// Standard hue order around the circle
var hueOrder = []int{1, 3, 2, 6, 4, 5}

// Gives neighbors around the circle alternating lightness, just enough for
// every neighboring pair to reach minColorDistance
func alternateLightness(hues, chromas map[int]float64) map[int]float64 {
	var offset float64
	for k, i := range hueOrder {
		j := hueOrder[(k+1)%len(hueOrder)]
		ci, cj := chromas[i], chromas[j]
		hi, hj := hues[i]*math.Pi/180, hues[j]*math.Pi/180
		da := ci*math.Cos(hi) - cj*math.Cos(hj)
		db := ci*math.Sin(hi) - cj*math.Sin(hj)
		if missing := minColorDistance*minColorDistance - da*da - db*db; missing > 0 {
			offset = math.Max(offset, math.Sqrt(missing)/2)
		}
	}
	offset = math.Min(offset, maxLightnessOffset)

	lights := map[int]float64{}
	for k, i := range hueOrder {
		lights[i] = normalLightness + offset*float64(1-2*(k%2))
	}
	return lights
}

// Moves the hues as little as possible so they keep the standard order around
// the circle with at least minGap degrees between neighbors. Hues are given
// unwrapped, as standard hue plus deviation
func separateHues(hues map[int]float64, minGap float64) {
	n := len(hueOrder)

	best, bestCost := []float64(nil), math.MaxFloat64
	for start := 0; start < n; start++ {
		// Unwrap so the sequence starting at this color increases around the
		// circle once, then subtract the gaps so the constraint becomes a
		// plain non-decreasing order
		y := make([]float64, n)
		for k := 0; k < n; k++ {
			h := hues[hueOrder[(start+k)%n]]
			if start+k >= n {
				h += 360
			}
			y[k] = h - float64(k)*minGap
		}
		z := nonDecreasingFit(y)

		var cost float64
		x := make([]float64, n)
		for k := range z {
			x[k] = z[k] + float64(k)*minGap
			cost += (z[k] - y[k]) * (z[k] - y[k])
		}
		if x[n-1]-x[0] > 360-minGap || cost >= bestCost {
			continue
		}
		best, bestCost = make([]float64, n), cost
		for k := range x {
			best[(start+k)%n] = x[k]
		}
	}

	for k, i := range hueOrder {
		if best != nil {
			hues[i] = best[k]
		} else {
			// No ordering fits, so spread the colors evenly
			hues[i] = standardHues[1] + float64(k)*360/float64(n)
		}
	}
}

// Least-squares non-decreasing fit (pool adjacent violators)
func nonDecreasingFit(y []float64) []float64 {
	type block struct {
		mean float64
		size int
	}
	var blocks []block
	for _, v := range y {
		blocks = append(blocks, block{v, 1})
		for len(blocks) > 1 && blocks[len(blocks)-2].mean > blocks[len(blocks)-1].mean {
			a, b := blocks[len(blocks)-2], blocks[len(blocks)-1]
			size := a.size + b.size
			blocks = append(blocks[:len(blocks)-2], block{(a.mean*float64(a.size) + b.mean*float64(b.size)) / float64(size), size})
		}
	}
	var out []float64
	for _, b := range blocks {
		for i := 0; i < b.size; i++ {
			out = append(out, b.mean)
		}
	}
	return out
}
