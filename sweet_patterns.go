package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"math/rand/v2"

	"github.com/fogleman/gg"
)

type sweetPatternTheme struct {
	name, motif           string
	paper, ink, secondary string
}

// Original vector patterns. Render only the selected one, rather than caching
// twenty full-size images in the bot's memory. Existing illustrated JPGs stay.
var sweetPatternThemes = [...]sweetPatternTheme{
	{"lavender-garden", "sprig", "#F3EDFA", "#9C83C9", "#8BAA8F"},
	{"mint-garden", "sprig", "#E8F5ED", "#81B49E", "#AAC889"},
	{"cherry-milk", "cherry", "#FFF0F1", "#D98194", "#9AB789"},
	{"peach-cherries", "cherry", "#FFF0DF", "#D99179", "#9CAF8E"},
	{"rose-ribbons", "bow", "#FBEAF2", "#D99DB8", "#E8BDCB"},
	{"blue-ribbons", "bow", "#EAF1FC", "#94AFD6", "#BED2EA"},
	{"lilac-butterflies", "butterfly", "#F3EDFC", "#B09BD9", "#DDC1E8"},
	{"lemon-butterflies", "butterfly", "#FFF9DF", "#DAC16B", "#EDDCA3"},
	{"cocoa-time", "cup", "#F7EDDE", "#B89B83", "#D2BAA0"},
	{"berry-tea", "cup", "#FCEBF0", "#C88FA4", "#E0B8C6"},
	{"sage-leaves", "leaf", "#ECF4E8", "#9BB68B", "#C3D0A7"},
	{"sea-leaves", "leaf", "#E6F4F4", "#88B4B3", "#ADD2C8"},
	{"pink-tulips", "tulip", "#FFF0F0", "#DFA0B4", "#A4B795"},
	{"apricot-tulips", "tulip", "#FFF4E4", "#DDB18D", "#ABB58E"},
	{"peach-melody", "note", "#FFF1E8", "#D7A18D", "#EAC3A3"},
	{"blue-melody", "note", "#ECF0FB", "#9CAAD0", "#C1C7E4"},
	{"mint-candies", "candy", "#EAF8F1", "#94C5B5", "#C3DED2"},
	{"berry-candies", "candy", "#FCECF6", "#CE9CC1", "#E5C0D9"},
	{"pastel-rainbows", "rainbow", "#FCF2E8", "#DCAAA9", "#B2C7BC"},
	{"sky-rainbows", "rainbow", "#ECF5FB", "#A9B6DB", "#D5C1D8"},
}

func drawSweetPattern(index int) image.Image {
	theme := sweetPatternThemes[index]
	dc := gg.NewContext(1200, 1200)
	gradient := gg.NewLinearGradient(0, 0, 1200, 1200)
	gradient.AddColorStop(0, color.White)
	var paper color.NRGBA
	paper.A = 255
	fmt.Sscanf(theme.paper, "#%02x%02x%02x", &paper.R, &paper.G, &paper.B)
	gradient.AddColorStop(1, paper)
	dc.SetFillStyle(gradient)
	dc.DrawRectangle(0, 0, 1200, 1200)
	dc.Fill()
	// Local, fixed seed keeps each wallpaper reproducible, without sharing state
	// with concurrent renders or changing random nickname/font selection.
	rng := rand.New(rand.NewPCG(uint64(index+1), 2718))
	for row := range 8 {
		for column := range 8 {
			x := float64(column)*175 - 20 + rng.Float64()*24
			if row%2 == 1 {
				x += 85
			}
			y := float64(row)*175 - 20 + rng.Float64()*24
			dc.Push()
			dc.Translate(x, y)
			dc.Rotate((rng.Float64() - .5) * .55)
			dc.Scale(.8+rng.Float64()*.35, .8+rng.Float64()*.35)
			drawSweetMotif(dc, theme)
			dc.Pop()
		}
	}
	return dc.Image()
}

func drawSweetMotif(dc *gg.Context, theme sweetPatternTheme) {
	dc.SetHexColor(theme.ink)
	dc.SetLineWidth(4)
	dc.SetLineCapRound()
	switch theme.motif {
	case "sprig":
		dc.SetHexColor(theme.secondary)
		dc.DrawLine(0, 39, 0, -30)
		dc.Stroke()
		dc.SetHexColor(theme.ink)
		for i := range 5 {
			y := -28. + float64(i)*11
			dc.DrawEllipse(-7, y, 5, 9)
			dc.DrawEllipse(7, y-4, 5, 9)
			dc.Fill()
		}
	case "cherry":
		dc.SetHexColor(theme.secondary)
		dc.MoveTo(-20, 18)
		dc.QuadraticTo(0, 1, 7, -25)
		dc.QuadraticTo(20, -8, 24, 21)
		dc.Stroke()
		dc.DrawEllipse(20, -24, 13, 6)
		dc.Fill()
		dc.SetHexColor(theme.ink)
		dc.DrawCircle(-20, 22, 14)
		dc.DrawCircle(24, 25, 14)
		dc.Fill()
	case "bow":
		for _, side := range []float64{-1, 1} {
			dc.MoveTo(0, 0)
			dc.CubicTo(side*52, -45, side*55, 37, 0, 0)
			dc.Fill()
			dc.SetHexColor(theme.secondary)
			dc.MoveTo(side*3, 5)
			dc.LineTo(side*23, 40)
			dc.LineTo(side*8, 35)
			dc.ClosePath()
			dc.Fill()
			dc.SetHexColor(theme.ink)
		}
		dc.DrawCircle(0, 0, 7)
		dc.Fill()
	case "butterfly":
		for _, side := range []float64{-1, 1} {
			dc.SetHexColor(theme.ink)
			dc.DrawEllipse(side*18, -13, 20, 24)
			dc.Fill()
			dc.SetHexColor(theme.secondary)
			dc.DrawEllipse(side*14, 17, 15, 17)
			dc.Fill()
		}
		dc.SetHexColor(theme.ink)
		dc.DrawLine(0, -22, 0, 26)
		dc.DrawLine(0, -20, -8, -33)
		dc.DrawLine(0, -20, 8, -33)
		dc.Stroke()
	case "cup":
		dc.DrawCircle(27, 8, 12)
		dc.Stroke()
		dc.DrawRoundedRectangle(-29, -14, 55, 44, 13)
		dc.Fill()
		dc.DrawLine(-35, 38, 35, 38)
		dc.Stroke()
		dc.SetHexColor(theme.secondary)
		for _, x := range []float64{-12, 8} {
			dc.MoveTo(x, -25)
			dc.CubicTo(x-12, -37, x+12, -40, x, -53)
			dc.Stroke()
		}
	case "leaf":
		for _, side := range []float64{-1, 1} {
			dc.MoveTo(0, 34)
			dc.QuadraticTo(side*48, 0, side*15, -37)
			dc.QuadraticTo(-side*8, -4, 0, 34)
			dc.Fill()
			dc.SetHexColor(theme.secondary)
		}
	case "tulip":
		dc.SetHexColor(theme.secondary)
		dc.DrawLine(0, 4, 0, 46)
		dc.Stroke()
		dc.DrawEllipse(-10, 27, 11, 6)
		dc.Fill()
		dc.SetHexColor(theme.ink)
		dc.MoveTo(-25, -31)
		dc.QuadraticTo(-25, 30, 0, 11)
		dc.QuadraticTo(25, 30, 25, -31)
		dc.LineTo(11, -18)
		dc.LineTo(0, -36)
		dc.LineTo(-11, -18)
		dc.ClosePath()
		dc.Fill()
	case "note":
		dc.DrawEllipse(-19, 25, 12, 8)
		dc.DrawEllipse(20, 15, 12, 8)
		dc.Fill()
		dc.MoveTo(-9, 25)
		dc.LineTo(-9, -29)
		dc.LineTo(30, -39)
		dc.LineTo(30, 15)
		dc.Stroke()
		dc.DrawLine(-9, -19, 30, -29)
		dc.Stroke()
	case "candy":
		for _, side := range []float64{-1, 1} {
			dc.MoveTo(side*21, 0)
			dc.LineTo(side*43, -18)
			dc.LineTo(side*39, 18)
			dc.ClosePath()
			dc.Fill()
		}
		dc.SetHexColor(theme.secondary)
		dc.DrawRoundedRectangle(-26, -19, 52, 38, 16)
		dc.Fill()
		dc.SetHexColor(theme.ink)
		dc.DrawLine(-8, -14, 8, 14)
		dc.Stroke()
	case "rainbow":
		for i, shade := range []string{theme.ink, theme.secondary, "#E5C992"} {
			dc.SetHexColor(shade)
			dc.SetLineWidth(7)
			dc.DrawArc(0, 22, 37-float64(i)*11, math.Pi, 2*math.Pi)
			dc.Stroke()
		}
	}
}
