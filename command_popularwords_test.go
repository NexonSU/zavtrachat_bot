package main

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestPopularWordsWeights(t *testing.T) {
	loc := time.FixedZone("MSK", 3*3600)
	now := time.Date(2026, 1, 1, 23, 59, 0, 0, loc)
	today := time.Date(2026, 1, 1, 0, 0, 0, 0, loc)
	score := popularWordScorer(now)
	for _, tc := range []struct {
		age    int
		weight float64
		recent int64
	}{
		{0, 1, 1}, {89, math.Exp2(-89.0 / 180), 1}, {90, math.Sqrt(.5), 0}, {180, .5, 0}, {360, .25, 0}, {-1, 0, 0},
	} {
		got, count := score([]wordDay{{DayTimestamp: today.AddDate(0, 0, -tc.age).Unix(), Uses: 1}})
		if math.Abs(got-tc.weight) > 1e-10 || count != tc.recent {
			t.Errorf("age %d: weight %g, count %d", tc.age, got, count)
		}
	}
	got, count := score([]wordDay{{DayTimestamp: today.Unix(), Uses: 58000, Messages: 1200}})
	if got != 10 || count != 58000 {
		t.Fatalf("adjusted weight %g, raw count %d", got, count)
	}
}

func TestPopularWords(t *testing.T) { setupTestEnv(t); checkPopularWords(t, &DB) }
func TestPopularWordsPostgres(t *testing.T) {
	setupTestEnv(t)
	db, err := gorm.Open(postgres.Open(isolatedPostgresDSN(t)), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	closeTestDB(t, db)
	if err := db.AutoMigrate(&Stats{}, &StatsWords{}); err != nil {
		t.Fatal(err)
	}
	checkPopularWords(t, db)
}

func checkPopularWords(t *testing.T, db *gorm.DB) {
	t.Helper()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var dictionary []StatsWords
	var stats []Stats
	// The new leader is outside the first batch by lifetime count.
	for id := int64(1); id <= 34; id++ {
		word := fmt.Sprintf("word%d", id)
		dictionary = append(dictionary, StatsWords{ID: id, Word: word, ShortWord: word})
		age, n := 360, int64(100)
		if id == 33 {
			age, n = 0, 40
		}
		if id == 34 {
			age, n = 0, 39
		}
		stats = append(stats, Stats{StatType: 4, ContextID: id, DayTimestamp: now.AddDate(0, 0, -age).Unix(), Count: n})
	}
	// Older usage contributes to rank only: 39 + 4/2 beats 40.
	stats = append(stats, Stats{StatType: 4, ContextID: 34, DayTimestamp: now.AddDate(0, 0, -180).Unix(), Count: 4})
	if err := db.Create(&dictionary).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&stats).Error; err != nil {
		t.Fatal(err)
	}
	rows, err := popularWordsTop(db, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 10 || rows[0].ContextID != 34 || rows[0].Total != 39 || rows[1].ContextID != 33 || rows[1].Total != 40 || rows[2].ContextID != 1 || rows[2].Total != 0 {
		t.Fatalf("popular %+v", rows)
	}
	original, err := rankedWords(db, "stat_type = ?", []any{4})
	if err != nil || len(original) != 10 || original[0].ContextID != 1 || original[0].Total != 100 {
		t.Fatalf("original %+v, %v", original, err)
	}
}

func TestPopularWordsReply(t *testing.T) {
	bot, client := setupTestEnv(t)
	dispatcher := ext.NewDispatcher(nil)
	for _, entry := range commandListConfig() {
		dispatcher.AddHandler(handlers.NewCommand(entry.command.Command, entry.response))
	}
	if err := DB.Create(&[]StatsWords{{ID: 1, Word: "кошки", ShortWord: "кошк"}, {ID: 2, Word: "кто-то", ShortWord: "кто-то"}}).Error; err != nil {
		t.Fatal(err)
	}
	today := GetStartOfDay()
	for _, s := range []Stats{{StatType: 4, ContextID: 1, DayTimestamp: today, Count: 3}, {StatType: 4, ContextID: 1, DayTimestamp: today - 200*86400, Count: 200}, {StatType: 4, ContextID: 2, DayTimestamp: today, Count: 300}} {
		if err := DB.Create(&s).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := dispatcher.ProcessUpdate(bot, &gotgbot.Update{Message: testMessage("/popularwords", testUser(42))}, nil); err != nil {
		t.Fatal(err)
	}
	calls := client.callsFor("sendMessage")
	if len(calls) != 1 {
		t.Fatalf("responses: %d", len(calls))
	}
	eph, _ := calls[0].Params["ephemeral_message_parameters"].(*gotgbot.EphemeralMessageParameters)
	if eph == nil || eph.ReceiverUserId != 42 {
		t.Fatal("not a caller-only response")
	}
	text := calls[0].Params["text"].(string)
	if !strings.Contains(text, "последние 90 дней") || !strings.Contains(text, "1. кошка — 3 раза") || strings.Contains(text, "кто-то") || strings.Contains(text, "203") || strings.Contains(text, "балл") {
		t.Fatal(text)
	}
	client.clearCalls()
	ctx := testContext(bot, "/popularwords", testUser(42))
	ctx.Message.Chat.Id = -999
	if err := PopularWords(bot, ctx); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(client.sentTexts(), ""); !strings.Contains(got, "только в основном чате") {
		t.Fatal(got)
	}
}
