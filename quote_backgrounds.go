package main

import (
	"embed"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"sync"

	"github.com/fogleman/gg"
)

const quoteWallpaperWidth = 1200
const quoteWallpaperHeight = 660
const quoteWallpaperCount = 8

//go:embed assets/quote-backgrounds/*.png
var quoteWallpaperFiles embed.FS

type quoteWallpaper struct {
	Name       string
	Foreground color.NRGBA
	Image      image.Image
}

var loadQuoteWallpapers = sync.OnceValues(func() ([quoteWallpaperCount]quoteWallpaper, error) {
	specs := [...]struct {
		name, file string
		foreground color.NRGBA
	}{
		{"light", "light.png", color.NRGBA{R: 24, G: 52, B: 56, A: 255}},
		{"night", "night.png", color.NRGBA{R: 255, G: 255, B: 255, A: 255}},
		{"lilac", "lilac.png", color.NRGBA{R: 52, G: 37, B: 78, A: 255}},
		{"mint", "mint.png", color.NRGBA{R: 18, G: 62, B: 62, A: 255}},
	}
	var backgrounds [quoteWallpaperCount]quoteWallpaper
	for i, spec := range specs {
		f, err := quoteWallpaperFiles.Open("assets/quote-backgrounds/" + spec.file)
		if err != nil {
			return backgrounds, err
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			return backgrounds, err
		}
		if img.Bounds().Dx() != quoteWallpaperWidth || img.Bounds().Dy() != quoteWallpaperHeight {
			return backgrounds, fmt.Errorf("размер фона цитаты не соответствует 1200×660")
		}
		backgrounds[i] = quoteWallpaper{spec.name, spec.foreground, img}
	}
	// Preserve the original artwork. Cache each tint once at wallpaper size.
	backgrounds[4] = tintQuoteWallpaper(backgrounds[0], "apricot", color.NRGBA{79, 38, 23, 255},
		color.NRGBA{255, 156, 105, 166}, color.NRGBA{255, 224, 122, 166})
	backgrounds[5] = tintQuoteWallpaper(backgrounds[2], "rose", color.NRGBA{86, 20, 54, 255},
		color.NRGBA{255, 173, 189, 154}, color.NRGBA{255, 221, 193, 154})
	backgrounds[6] = tintQuoteWallpaper(backgrounds[1], "emerald", color.NRGBA{235, 255, 242, 255},
		color.NRGBA{0, 100, 73, 151}, color.NRGBA{7, 57, 48, 151})
	backgrounds[7] = tintQuoteWallpaper(backgrounds[1], "cherry", color.NRGBA{255, 241, 220, 255},
		color.NRGBA{98, 18, 68, 160}, color.NRGBA{150, 34, 41, 160})
	return backgrounds, nil
})

func tintQuoteWallpaper(base quoteWallpaper, name string, ink, top, bottom color.NRGBA) quoteWallpaper {
	img := image.NewRGBA(base.Image.Bounds())
	draw.Draw(img, img.Bounds(), base.Image, image.Point{}, draw.Src)
	gradient := gg.NewLinearGradient(0, 0, 0, quoteWallpaperHeight)
	gradient.AddColorStop(0, top)
	gradient.AddColorStop(1, bottom)
	for y := range quoteWallpaperHeight {
		row := image.Rect(0, y, quoteWallpaperWidth, y+1)
		draw.Draw(img, row, image.NewUniform(gradient.ColorAt(0, y)), image.Point{}, draw.Over)
	}
	return quoteWallpaper{Name: name, Foreground: ink, Image: img}
}

func drawQuoteWallpaper(dc *gg.Context, wallpaper quoteWallpaper, width, height int) {
	bounds := wallpaper.Image.Bounds()
	scale := math.Max(float64(width)/float64(bounds.Dx()), float64(height)/float64(bounds.Dy()))
	dc.Push()
	dc.Translate((float64(width)-float64(bounds.Dx())*scale)/2, (float64(height)-float64(bounds.Dy())*scale)/2)
	dc.Scale(scale, scale)
	dc.DrawImage(wallpaper.Image, -bounds.Min.X, -bounds.Min.Y)
	dc.Pop()
}

func setQuoteInk(dc *gg.Context, wallpaper quoteWallpaper, opacity float64) {
	c := wallpaper.Foreground
	dc.SetRGBA(float64(c.R)/255, float64(c.G)/255, float64(c.B)/255, opacity)
}
