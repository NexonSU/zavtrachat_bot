package main

import (
	"slices"
	"strings"
	"testing"
)

func TestStatsTokens(t *testing.T) {
	for input, want := range map[string]string{
		"кот.собака":                                                           "кот собака",
		"Кот,собака\n«МИР»\tчай—кофе":                                          "кот собака мир чай кофе",
		"- — -- 123 😂 ))) ... № :":                                             "",
		"кто-то интернет-магазин PS5 ИИ it's":                                  "кто-то интернет-магазин ps5 ии it's",
		"кот https://site.ru/a?b=c t.me/chat/12 www.site.com пример.рф собака": "кот собака",
	} {
		if got := statsTokens(input); !slices.Equal(got, strings.Fields(want)) {
			t.Errorf("%q: %v", input, got)
		}
	}
}
func TestStatsLemma(t *testing.T) {
	for word, want := range map[string]string{"кошки": "кошка", "кошка": "кошка", "покупал": "покупать", "собаки": "собака", "чай": "чай", "стали": "стали", "ps5": "ps5", "зззабв": "зззабв"} {
		if got := statsLemma(word); got != want {
			t.Errorf("%s -> %s, want %s", word, got, want)
		}
	}
}
func TestStatsTokensHistory(t *testing.T) {
	bot, client := setupTestEnv(t)
	for i, w := range []string{"-", "—", "---", "🥳", "123", ":", "№", ";", "...", "https://sitecom/x", "кто-то", "собаки"} {
		id := int64(i + 1)
		if err := DB.Create(&StatsWords{ID: id, Word: w, ShortWord: w}).Error; err != nil {
			t.Fatal(err)
		}
		if err := statsAdd(4, GetStartOfDay(), id, 12-int64(i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := StatsTop(bot, testContext(bot, "/stats words", testUser(42))); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(client.sentTexts(), ""); !strings.Contains(got, "1. собака - 1 раз") || strings.Contains(got, "2. ") {
		t.Fatal(got)
	}
}
