package main

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/PaulSonOfLars/gotgbot/v2"
)

const quoteRejectedText = "Хехе, попа, а не цитата, выбери другое."

const quotePhraseWindow = 32

// Token-window matching accepts spacing/punctuation, ё/е, repeated letters and
// common Russian spellings, without matching a substring inside another word.
var rejectedQuotePhrase = regexp.MustCompile(`^(?:п[оа]?ш[ео]?л(?:а|о|и(?:те)?|те)?|иди(?:те)?)(?:ка|ты|вы){0,2}нахуй$`)

func quoteWords(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
}

func quoteForbidden(text string) bool {
	words := quoteWords(text)
	if len(words) == 1 {
		letters := 0
		for _, r := range words[0] {
			if unicode.IsLetter(r) {
				letters++
			}
		}
		if letters > 0 && letters <= 4 && letters == utf8.RuneCountInString(words[0]) {
			return true
		}
	}
	normalized, starts, ends := quoteNormalizedWords(words)
	for _, start := range starts {
		next, _ := slices.BinarySearch(ends, start+1)
		for _, end := range ends[next:] {
			if end-start > quotePhraseWindow {
				break
			}
			if rejectedQuotePhrase.MatchString(string(normalized[start:end])) {
				return true
			}
		}
	}
	return false
}

func quoteNormalizedWords(words []string) (normalized []rune, starts, ends []int) {
	for _, word := range words {
		first := true
		for _, r := range strings.ReplaceAll(strings.ToLower(word), "ё", "е") {
			repeated := len(normalized) > 0 && normalized[len(normalized)-1] == r
			if first {
				start := len(normalized)
				if repeated {
					start--
				}
				if len(starts) == 0 || starts[len(starts)-1] != start {
					starts = append(starts, start)
				}
				first = false
			}
			if !repeated {
				normalized = append(normalized, r)
			}
		}
		if len(ends) == 0 || ends[len(ends)-1] != len(normalized) {
			ends = append(ends, len(normalized))
		}
	}
	return normalized, starts, ends
}

// Telegram quote text replaces the source text regardless of the optional is_manual flag.
// Position is approximate UTF-16; substring validation avoids splitting emoji.
func quoteSelectedContent(message *gotgbot.Message) (quoteContent, bool) {
	q := quoteFromMessage(message.ReplyToMessage)
	if message.Quote != nil {
		selected := message.Quote.Text
		if selected == "" || !strings.Contains(q.Text, selected) {
			return q, false
		}
		q.Text = selected
	}
	return q, true
}

// Ellipses mark omitted source text; moderation always uses the raw selection.
func quoteDisplayText(source, selected string, quote *gotgbot.TextQuote) string {
	start := strings.Index(source, selected)
	if start < 0 {
		return selected
	}
	if quote != nil {
		units := int64(0)
		for offset, r := range source {
			if units == quote.Position && strings.HasPrefix(source[offset:], selected) {
				start = offset
				break
			}
			units++
			if r > 0xffff {
				units++
			}
		}
	}
	text := strings.TrimSpace(selected)
	if strings.TrimSpace(source[:start]) != "" {
		text = "..." + text
	}
	if strings.TrimSpace(source[start+len(selected):]) != "" {
		text += "..."
	}
	return text
}
