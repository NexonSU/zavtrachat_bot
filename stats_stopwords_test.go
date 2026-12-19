package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/neonxp/StemmerRu"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestStatsWordsStopList(t *testing.T) {
	for _, word := range []string{"и", "но", "я", "меня", "ними", "это", "всё", "все", "её", "ее", "чтобы", "для", "же", "было", "and", "the", "their", "is", "it's", "что-то", "кого-нибудь", "кое-что", "какой-либо", "который-то", "из-за", "поэтому", "мою", "этом", "сам", "нашу", "ничьё", "нечего", "какую-нибудь"} {
		if !slices.Contains(statsWordsStopList, word) {
			t.Errorf("missing stop word %q", word)
		}
	}
	for _, word := range []string{"кот", "мир", "ии", "чат", "чай", "код", "пот", "игра", "книга", "союз", "местоимение", "android", "thisisfine"} {
		if slices.Contains(statsWordsStopList, word) {
			t.Errorf("content word excluded: %q", word)
		}
	}
}

// Model already-collected history, with more than ten stop words ahead of the
// useful words. Filtering a fetched top-10 would otherwise leave an empty top.
func seedStatsWordsFilter(t *testing.T) {
	t.Helper()
	words := append(strings.Fields("и а но я ты он мы это что для на по всё все её ее and THE is it's"),
		strings.Fields("кот мир ии чат чай код пот игра книга кофе музыка дом")...)
	for i, word := range words {
		id := int64(i + 1)
		if err := DB.Create(&StatsWords{ID: id, Word: word, ShortWord: StemmerRu.Stem(word)}).Error; err != nil {
			t.Fatal(err)
		}
		for _, age := range []int64{0, 3, 10} {
			count := int64(1000 - i)
			if i >= 20 {
				count = int64(20 - (i - 20))
			}
			if err := statsAdd(4, GetStartOfDay()-age*86400, id, count); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func assertStatsWordsFiltered(t *testing.T, text, period string, multiplier int) {
	t.Helper()
	if !strings.Contains(text, "за "+period) {
		t.Fatalf("wrong period: %s", text)
	}
	want := strings.Fields("кот мир ии чат чай код пот игра книга кофе")
	var ranked []string
	for _, line := range strings.Split(text, "\n") {
		if len(line) > 0 && line[0] >= '0' && line[0] <= '9' {
			ranked = append(ranked, line)
		}
	}
	if len(ranked) != 10 {
		t.Fatalf("expected ten meaningful words, got %v", ranked)
	}
	for i, word := range want {
		prefix := fmt.Sprintf("%d. %s - %d ", i+1, word, (20-i)*multiplier)
		if !strings.HasPrefix(ranked[i], prefix) {
			t.Errorf("rank %d: %q, want prefix %q", i+1, ranked[i], prefix)
		}
	}
}

func TestStatsWordsFilterHistoricalPeriods(t *testing.T) {
	bot, client := setupTestEnv(t)
	seedStatsWordsFilter(t)
	for _, tc := range []struct {
		arg, period string
		multiplier  int
	}{{"day", "сутки", 1}, {"week", "неделю", 2}, {"", "всё время", 3}} {
		t.Run(tc.period, func(t *testing.T) {
			client.clearCalls()
			if err := StatsTop(bot, testContext(bot, "/stats words "+tc.arg, testUser(42))); err != nil {
				t.Fatal(err)
			}
			assertStatsWordsFiltered(t, strings.Join(client.sentTexts(), "\n"), tc.period, tc.multiplier)
		})
	}
	var count int64
	if err := DB.Model(&StatsWords{}).Count(&count).Error; err != nil || count != 32 {
		t.Fatalf("history dictionary changed: %d, %v", count, err)
	}
	var row Stats
	if err := DB.Where("stat_type = 4 AND context_id = 1 AND day_timestamp = ?", GetStartOfDay()).First(&row).Error; err != nil || row.Count != 1000 {
		t.Fatalf("historical stop-word counter changed: %+v, %v", row, err)
	}
}

func TestStatsWordsFilterEmptyTop(t *testing.T) {
	bot, client := setupTestEnv(t)
	if err := DB.Create(&StatsWords{ID: 1, Word: "я", ShortWord: "я"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := statsAdd(4, GetStartOfDay(), 1, 100); err != nil {
		t.Fatal(err)
	}
	if err := StatsTop(bot, testContext(bot, "/stats words", testUser(42))); err != nil {
		t.Fatal(err)
	}
	text := strings.Join(client.sentTexts(), "\n")
	if !strings.Contains(text, "Пока нет слов для топа.") || strings.Contains(text, "1. ") {
		t.Fatalf("wrong empty filtered top: %s", text)
	}
}

func TestStatsWordsFilterPostgres(t *testing.T) {
	bot, client := setupTestEnv(t)
	db, err := gorm.Open(postgres.Open(isolatedPostgresDSN(t)), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	closeTestDB(t, db)
	DB = *db
	if err := DB.AutoMigrate(&StatsWords{}, &Stats{}); err != nil {
		t.Fatal(err)
	}
	seedStatsWordsFilter(t)
	if err := StatsTop(bot, testContext(bot, "/stats words", testUser(42))); err != nil {
		t.Fatal(err)
	}
	assertStatsWordsFiltered(t, strings.Join(client.sentTexts(), "\n"), "всё время", 3)
}
