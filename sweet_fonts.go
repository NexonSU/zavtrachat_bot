package main

import (
	"embed"
	"fmt"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
)

//go:embed assets/sweet-fonts/*.ttf
var sweetFontFiles embed.FS

var sweetExtraTypefaces = [...]string{"Neucha", "Marmelad-Regular", "Lobster-Regular", "Pacifico-Regular"}

const sweetTypefaceCount = len(quoteTypefaces) + len(sweetExtraTypefaces)

var loadSweetFonts = sync.OnceValues(func() ([]*opentype.Font, error) {
	fonts := make([]*opentype.Font, 0, len(sweetExtraTypefaces))
	for _, name := range sweetExtraTypefaces {
		data, err := sweetFontFiles.ReadFile("assets/sweet-fonts/" + name + ".ttf")
		if err != nil {
			return nil, err
		}
		tf, err := opentype.Parse(data)
		if err != nil {
			return nil, fmt.Errorf("parse sweet font %s: %w", name, err)
		}
		fonts = append(fonts, tf)
	}
	return fonts, nil
})

func sweetCaptionFace(size float64, index int) (font.Face, error) {
	if index < 0 || index >= sweetTypefaceCount {
		return nil, fmt.Errorf("invalid sweet typeface")
	}
	fs, err := loadQuoteFonts()
	if err != nil {
		return nil, err
	}
	if index < len(quoteTypefaces) {
		return fs.bodyFace(size, index)
	}
	fonts, err := loadSweetFonts()
	if err != nil {
		return nil, err
	}
	base, err := fs.newFace(size, true)
	if err != nil {
		return nil, err
	}
	primary, err := opentype.NewFace(fonts[index-len(quoteTypefaces)], &opentype.FaceOptions{
		Size: size, DPI: 72, Hinting: font.HintingFull,
	})
	if err != nil {
		base.Close()
		return nil, err
	}
	// Keep Cyrillic, emoji and unusual user names even if a decorative font lacks a glyph.
	return &quoteFace{primary: primary, fallback: base}, nil
}
