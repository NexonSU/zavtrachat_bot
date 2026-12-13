package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"
	"unicode/utf16"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/fogleman/gg"
)

func TestQuoteWallpapersSameDimensionsAndContrast(t *testing.T) {
	backgrounds, err := loadQuoteWallpapers()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[[sha256.Size]byte]bool{}
	heights := map[int]int{}
	var selected quoteStyle
	var expected [sha256.Size]byte
	q := quoteContent{Text: "Сначала сделаем красиво.\nА потом ещё красивее. 😎", Author: "Автор сообщения", Date: 1793273820}
	q.DisplayText = "..." + q.Text + "..."
	avatar := quoteTestAvatar()
	previewDir := os.Getenv("ZAVTRA_QUOTE_PREVIEW_DIR")
	for i, bg := range backgrounds {
		if got := bg.Image.Bounds().Size(); got.X != 1200 || got.Y != 660 {
			t.Fatalf("%s: %v", bg.Name, got)
		}
		style := quoteStyle{wallpaper: i, font: i % len(quoteTypefaces)}
		img, err := drawQuoteCard(q, avatar, style)
		if err != nil {
			t.Fatal(err)
		}
		if bg.Name == "emerald" {
			selected = style
			expected = quoteCardPixelDigest(img)
		}
		digest := quoteCardPixelDigest(bg.Image)
		if seen[digest] {
			t.Fatal("themes rendered identically")
		}
		seen[digest] = true
		if heights[style.font] == 0 {
			heights[style.font] = img.Bounds().Dy()
		}
		if img.Bounds().Dx() != 1200 || img.Bounds().Dy() < 660 || img.Bounds().Dy() != heights[style.font] {
			t.Fatalf("card size differs: %s %v", bg.Name, img.Bounds())
		}
		backgroundOnly := gg.NewContext(1200, img.Bounds().Dy())
		drawQuoteWallpaper(backgroundOnly, bg, 1200, img.Bounds().Dy())
		// Visible author and date outside the avatar mask, on every light/dark theme.
		footerY := img.Bounds().Dy() - int(quoteCardPadding+quoteAvatarDiameter)
		for _, band := range []struct {
			name        string
			top, bottom int
		}{{"author", footerY + 35, footerY + 78}, {"date", footerY + 90, footerY + 120}} {
			changed := 0
			for y := band.top; y < band.bottom; y++ {
				for x := int(quoteCardPadding + quoteAvatarDiameter + quoteAuthorGap); x < 1100; x++ {
					r, g, b, _ := img.At(x, y).RGBA()
					br, green, bb, _ := backgroundOnly.Image().At(x, y).RGBA()
					if absQuoteChannel(int(r>>8)-int(br>>8)) > 30 || absQuoteChannel(int(g>>8)-int(green>>8)) > 30 || absQuoteChannel(int(b>>8)-int(bb>>8)) > 30 {
						changed++
					}
				}
			}
			if changed < 30 {
				t.Fatalf("%s invisible on %s", band.name, bg.Name)
			}
		}
		// Thick underline: at least seven consecutive solid rows over 220px.
		maxRun, run := 0, 0
		for y := 168; y < footerY; y++ {
			solid := 0
			for x := int(quoteCardPadding) + 16; x < int(quoteCardPadding)+240; x++ {
				r, g, b, _ := img.At(x, y).RGBA()
				if absQuoteChannel(int(r>>8)-int(bg.Foreground.R)) < 4 && absQuoteChannel(int(g>>8)-int(bg.Foreground.G)) < 4 && absQuoteChannel(int(b>>8)-int(bg.Foreground.B)) < 4 {
					solid++
				}
			}
			if solid >= 220 {
				run++
				if run > maxRun {
					maxRun = run
				}
			} else {
				run = 0
			}
		}
		if maxRun < 7 {
			t.Fatalf("bold underline absent on %s", bg.Name)
		}
		if previewDir != "" {
			if err := os.MkdirAll(previewDir, 0755); err != nil {
				t.Fatal(err)
			}
			var data bytes.Buffer
			if err := png.Encode(&data, img); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(previewDir, fmt.Sprintf("quote-%d-%s.png", i+1, bg.Name)), data.Bytes(), 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Fix the style when testing fragment selection. This keeps pixel checks
	// independent of randomness without rendering every font on every background.
	bot, client := setupTestEnv(t)
	avatarPath := filepath.Join(t.TempDir(), "avatar.png")
	if err := os.WriteFile(avatarPath, quoteAvatarPNG(t), 0600); err != nil {
		t.Fatal(err)
	}
	fakeMediaFile(t, client, avatarPath)
	client.setResult("getUserProfilePhotos", json.RawMessage(`{"total_count":1,"photos":[[{"file_id":"avatar","width":160,"height":160}]]}`))
	var sent []byte
	client.Observe = func(method string, params map[string]any) {
		if method == "sendPhoto" {
			if f, ok := params["photo"].(*gotgbot.FileReader); ok {
				sent, _ = io.ReadAll(f.Data)
			}
		}
	}
	prefix := "Полное сообщение 😎. "
	source := testMessage(prefix+q.Text+" И ещё заключение.", testUser(77))
	source.From.FirstName = "Автор"
	source.From.LastName = "сообщения"
	source.Date = q.Date
	ctx := testReplyContext(bot, "/quote лишние аргументы", testUser(100), source)
	// Decode the incoming Telegram payload with the optional is_manual flag absent.
	quoteJSON, err := json.Marshal(map[string]any{"text": q.Text, "position": len(utf16.Encode([]rune(prefix)))})
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(quoteJSON, &ctx.Message.Quote); err != nil {
		t.Fatal(err)
	}
	if err := quoteWithLookup(bot, ctx, recoverQuoteSelection, selected); err != nil {
		t.Fatal(err)
	}
	checkSelectedCard := func() {
		t.Helper()
		img, err := png.Decode(bytes.NewReader(sent))
		if err != nil {
			t.Fatalf("invalid PNG sent: %v", err)
		}
		if img.Bounds().Size() != image.Pt(1200, heights[selected.font]) || quoteCardPixelDigest(img) != expected {
			t.Fatal("sent card did not contain exactly the selected text and original attribution")
		}
	}
	checkSelectedCard()
	// Bot API omitted the quote: the same selected fragment must be rendered after native recovery.
	sent = nil
	ctx.Message.Quote = nil
	if err := quoteWithLookup(bot, ctx, func(*gotgbot.Message) (string, error) { return q.Text, nil }, selected); err != nil {
		t.Fatal(err)
	}
	checkSelectedCard()
	if previewDir != "" {
		if err := os.WriteFile(filepath.Join(previewDir, "quote-selected-fragment.png"), sent, 0644); err != nil {
			t.Fatal(err)
		}
		short := q
		short.Text = "Жизнь прекрасна."
		short.DisplayText = ""
		data, err := renderQuote(short, quoteTestAvatar(), quoteStyle{wallpaper: 1})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(previewDir, "quote-short.png"), data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, bg := range backgrounds {
		switch bg.Name {
		case "night", "emerald", "cherry":
			if bg.Foreground.R < 220 {
				t.Fatalf("%s needs light text", bg.Name)
			}
		default:
			if bg.Foreground.R > 100 {
				t.Fatalf("%s needs dark text", bg.Name)
			}
		}
	}
	for _, invalid := range []quoteStyle{{wallpaper: -1}, {wallpaper: quoteWallpaperCount}, {font: -1}, {font: len(quoteTypefaces)}} {
		if _, err := renderQuote(q, nil, invalid); err == nil {
			t.Fatalf("invalid style accepted: %+v", invalid)
		}
	}
}

func TestQuoteTypefaces(t *testing.T) {
	fs, err := loadQuoteFonts()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[[sha256.Size]byte]bool{}
	for i, tf := range quoteTypefaces {
		t.Run(tf.name, func(t *testing.T) {
			face, err := fs.bodyFace(48, i)
			if err != nil {
				t.Fatal(err)
			}
			defer face.Close()
			for _, r := range "Съешь ещё этих мягких французских булок, да выпей чаю. Ёж ABC 123 😎🔥❤" {
				if _, ok := face.GlyphAdvance(r); !ok {
					t.Fatalf("missing glyph %U", r)
				}
			}
			dc := gg.NewContext(480, 72)
			dc.SetFontFace(face)
			dc.SetRGB(1, 1, 1)
			dc.DrawString("Ёжик в тумане", 4, 55)
			digest := quoteCardPixelDigest(dc.Image())
			if seen[digest] {
				t.Fatal("duplicate Cyrillic typeface")
			}
			seen[digest] = true
		})
	}
}

// Use the same pixel format for the renderer's image and a decoded PNG.
func quoteCardPixelDigest(img image.Image) [sha256.Size]byte {
	pixels := image.NewRGBA(image.Rectangle{Max: img.Bounds().Size()})
	draw.Draw(pixels, pixels.Bounds(), img, img.Bounds().Min, draw.Src)
	return sha256.Sum256(pixels.Pix)
}

func absQuoteChannel(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
