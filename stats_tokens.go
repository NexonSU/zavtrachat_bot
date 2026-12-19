package main

import (
	"regexp"
	"strings"
	"sync"
	"unicode"

	"github.com/aaaton/golem/v4/dicts/ru"
	"golang.org/x/net/publicsuffix"
)

var (
	statsLink  = regexp.MustCompile("(?i)(?:[a-z][a-z0-9+.-]*://|www\\.)[^\\s<>«»]+|(?:[\\pL\\d_-]+\\.)+[\\pL]{2,}(?::\\d+)?(?:[/?#][^\\s<>«»]*)?")
	statsToken = regexp.MustCompile("[\\pL\\pN]+(?:[-'][\\pL\\pN]+)*")
)

func statsTokens(text string) []string {
	text = statsLink.ReplaceAllStringFunc(text, func(match string) string {
		// A missing space after a period is common in chat. For bare hosts
		// require a known suffix, so "кот.собака" still yields two words.
		host, _, _ := strings.Cut(strings.ToLower(match), "/")
		host, _, _ = strings.Cut(host, "?")
		host, _, _ = strings.Cut(host, "#")
		host, _, _ = strings.Cut(host, ":")
		_, known := publicsuffix.PublicSuffix(host)
		if known || strings.Contains(match, "://") || strings.HasPrefix(host, "www.") || strings.HasSuffix(host, ".рф") {
			return " "
		}
		return match
	})
	text = strings.ReplaceAll(strings.ToLower(text), "’", "'")
	words := statsToken.FindAllString(text, -1)
	out := words[:0]
	for _, word := range words {
		if strings.IndexFunc(word, unicode.IsLetter) >= 0 {
			out = append(out, word)
		}
	}
	return out
}

// The bundled dictionary is a TSV of lemma followed by inflections. Build
// one read-only index on first use, keeping ambiguous forms unchanged.
// Some plural nouns are also dictionary headwords (кошки and кошка).
var statsLemmas = sync.OnceValue(func() map[string]string {
	data, err := ru.New().GetResource()
	if err != nil {
		return nil
	}
	dict := string(data)
	forms := make(map[string]string, strings.Count(dict, "\t"))
	for line := range strings.SplitSeq(dict, "\n") {
		base, rest, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		for form := range strings.SplitSeq(rest, "\t") {
			if prev, seen := forms[form]; seen && prev != base {
				forms[form] = ""
			} else {
				forms[form] = base
			}
		}
	}
	for line := range strings.SplitSeq(dict, "\n") {
		base, rest, _ := strings.Cut(line, "\t")
		other := forms[base]
		// Prefer singular for reciprocal noun entries. Keep other headwords
		// intact (e.g. чай also occurs as an imperative of чаять).
		plural := strings.HasSuffix(base, "и") || strings.HasSuffix(base, "ы")
		singular := strings.HasSuffix(other, "а") || strings.HasSuffix(other, "я")
		if !plural || !singular || !strings.Contains("\t"+rest+"\t", "\t"+other+"\t") {
			delete(forms, base)
		}
	}
	return forms
})

func statsLemma(word string) string {
	if strings.IndexFunc(word, func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) }) >= 0 {
		if lemma := statsLemmas()[strings.ToLower(word)]; lemma != "" {
			return lemma
		}
	}
	return word
}
