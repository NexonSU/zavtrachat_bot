package main

import (
	"bytes"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fogleman/gg"
)

func TestSweetVocabulary(t *testing.T) {
	seen := map[string]bool{}
	for _, name := range sweetNames {
		if name == "" || name != strings.TrimSpace(name) || seen[name] {
			t.Fatalf("empty, padded or duplicate nickname: %q", name)
		}
		seen[name] = true
	}
}

func TestSweetTypefaces(t *testing.T) {
	seen := map[[32]byte]bool{}
	for index := range sweetTypefaceCount {
		t.Run(fmt.Sprint(index), func(t *testing.T) {
			face, err := sweetCaptionFace(48, index)
			if err != nil {
				t.Fatal(err)
			}
			defer face.Close()
			for _, r := range "Съешь ещё этих мягких французских булок. Ёж ABC 123 😎🔥❤" {
				if _, ok := face.GlyphAdvance(r); !ok {
					t.Fatalf("missing glyph %U", r)
				}
			}
			dc := gg.NewContext(600, 80)
			dc.SetFontFace(face)
			dc.SetRGB(1, 1, 1)
			dc.DrawString("Ёжик, ты солнышко!", 10, 55)
			digest := quoteCardPixelDigest(dc.Image())
			if seen[digest] {
				t.Fatal("duplicate Cyrillic typeface")
			}
			seen[digest] = true
		})
	}
	for _, index := range []int{-1, sweetTypefaceCount} {
		if _, err := sweetCaptionFace(48, index); err == nil {
			t.Fatalf("invalid font accepted: %d", index)
		}
	}
}

func TestSweetBackgrounds(t *testing.T) {
	seen := map[[32]byte]bool{}
	for index, theme := range sweetPatternThemes {
		t.Run(theme.name, func(t *testing.T) {
			img := drawSweetPattern(index)
			if img.Bounds().Dx() != 1200 || img.Bounds().Dy() != 1200 {
				t.Fatal(img.Bounds())
			}
			digest := quoteCardPixelDigest(img)
			if seen[digest] {
				t.Fatal("duplicate wallpaper")
			}
			seen[digest] = true
		})
	}
}

func TestSweetRenderStyles(t *testing.T) {
	backgrounds, err := loadSweetBackgrounds()
	if err != nil {
		t.Fatal(err)
	}
	// Cover every font, both portrait paths and the longest caption. Optional
	// previews cover every background as well, without slowing down normal CI.
	count := sweetTypefaceCount
	dir := os.Getenv("SWEET_PREVIEW_DIR")
	if dir != "" {
		count = len(backgrounds) + len(sweetPatternThemes)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	longest := ""
	for _, nickname := range sweetNames {
		if len([]rune(nickname)) > len([]rune(longest)) {
			longest = nickname
		}
	}
	for index := range count {
		t.Run(fmt.Sprint(index), func(t *testing.T) {
			avatar := quoteTestAvatar()
			if index%2 == 0 {
				avatar = nil
			}
			style := sweetStyle{wallpaper: len(backgrounds) + index%len(sweetPatternThemes), typeface: index % sweetTypefaceCount}
			name, nickname := strings.Repeat("Кот 🐈 ", 25), longest
			if dir != "" {
				style.wallpaper = index
				name, nickname = "Котик", sweetNames[(index*7+50)%len(sweetNames)]
			}
			data, err := renderSweetStyle(name, avatar, nickname, style)
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(bytes.NewReader(data))
			if err != nil || img.Bounds().Dx() != 1200 || img.Bounds().Dy() != 1200 {
				t.Fatal("invalid card", err)
			}
			if len(data) >= 10*1024*1024 {
				t.Fatal("card exceeds Telegram photo size limit")
			}
			if dir != "" {
				if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("sweet-%02d.png", index)), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
	for _, index := range []int{-1, len(backgrounds) + len(sweetPatternThemes)} {
		if _, err := renderSweetStyle("Кот", nil, "солнышко", sweetStyle{wallpaper: index}); err == nil {
			t.Fatalf("invalid background accepted: %d", index)
		}
	}
}
