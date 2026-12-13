package main

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"math/rand/v2"
	"sync"

	"github.com/fogleman/gg"
	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/webp"
)

//go:embed assets/nishev-animals/*.webp
var nishevAnimalFiles embed.FS

var loadNishevAnimals = sync.OnceValues(func() ([]image.Image, error) {
	const dir = "assets/nishev-animals"
	files, err := nishevAnimalFiles.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	animals := make([]image.Image, 0, len(files))
	for _, file := range files {
		f, err := nishevAnimalFiles.Open(dir + "/" + file.Name())
		if err != nil {
			return nil, err
		}
		animal, err := webp.Decode(f)
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("decode animal %s: %w", file.Name(), err)
		}
		animals = append(animals, animal)
	}
	return animals, nil
})

func renderRandomNishevCard(text string) ([]byte, error) {
	animals, err := loadNishevAnimals()
	if err != nil {
		return nil, err
	}
	wallpapers, err := loadQuoteWallpapers()
	if err != nil {
		return nil, err
	}
	return renderNishevCard(text, animals[rand.IntN(len(animals))], wallpapers[rand.IntN(len(wallpapers))])
}

func renderNishevCard(text string, animal image.Image, wallpaper quoteWallpaper) ([]byte, error) {
	const width, height = 960, 800
	const animalBottom = 747
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	dc := gg.NewContextForRGBA(canvas)
	drawQuoteWallpaper(dc, wallpaper, width, height)

	bounds := animal.Bounds()
	scale := math.Min(858/float64(bounds.Dx()), 508/float64(bounds.Dy()))
	animalWidth := int(math.Round(float64(bounds.Dx()) * scale))
	animalHeight := int(math.Round(float64(bounds.Dy()) * scale))
	animalLeft := (width - animalWidth) / 2
	dc.SetRGBA(.12, .26, .24, .025)
	for spread := .32; spread <= .48; spread += .03 {
		dc.DrawEllipse(width/2, animalBottom-3, float64(animalWidth)*spread, 13+spread*22)
		dc.Fill()
	}
	animalRect := image.Rect(animalLeft, animalBottom-animalHeight, animalLeft+animalWidth, animalBottom)
	draw.CatmullRom.Scale(canvas, animalRect, animal, bounds, draw.Over, nil)

	// Match the title panel to the ink, including light ink on dark themes.
	if color.GrayModel.Convert(wallpaper.Foreground).(color.Gray).Y > 127 {
		dc.SetRGBA(0, 0, 0, .44)
	} else {
		dc.SetRGBA(1, 1, 1, .84)
	}
	dc.DrawRoundedRectangle(64, 56, width-128, 155, 38)
	dc.Fill()
	setQuoteInk(dc, wallpaper, 1)
	if err := drawNishevTitle(dc, text); err != nil {
		return nil, err
	}

	var data bytes.Buffer
	if err := jpeg.Encode(&data, canvas, &jpeg.Options{Quality: 93}); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}

func drawNishevTitle(dc *gg.Context, text string) error {
	fonts, err := loadQuoteFonts()
	if err != nil {
		return err
	}
	for _, size := range []float64{104, 84, 66, 52, 40} {
		face, err := fonts.newFace(size, true)
		if err != nil {
			return err
		}
		dc.SetFontFace(face)
		lines := quoteWrap(dc, text, 748)
		lineHeight := size * 1.09
		if float64(len(lines))*lineHeight > 136 {
			face.Close()
			continue
		}
		for _, r := range text {
			if _, ok := face.GlyphAdvance(r); !ok {
				face.Close()
				return fmt.Errorf("unsupported card character %U", r)
			}
		}
		centerX := float64(dc.Width()) / 2
		centerY := 133.5 - float64(len(lines)-1)*lineHeight/2
		for _, line := range lines {
			bounds, _ := font.BoundString(face, line)
			dc.DrawString(line, centerX-float64(bounds.Min.X+bounds.Max.X)/128, centerY-float64(bounds.Min.Y+bounds.Max.Y)/128)
			centerY += lineHeight
		}
		face.Close()
		return nil
	}
	return fmt.Errorf("word does not fit on the card")
}
