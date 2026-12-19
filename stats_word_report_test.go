package main

import (
	"strings"
	"testing"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/neonxp/StemmerRu"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestWordReport(t *testing.T)         { checkWordReport(t, false) }
func TestWordReportPostgres(t *testing.T) { checkWordReport(t, true) }

func checkWordReport(t *testing.T, pg bool) {
	t.Helper()
	bot, client := setupTestEnv(t)
	if pg {
		db, err := gorm.Open(postgres.Open(isolatedPostgresDSN(t)), &gorm.Config{})
		if err != nil {
			t.Fatal(err)
		}
		closeTestDB(t, db)
		DB = *db
		if err := DB.AutoMigrate(&Stats{}, &StatsWords{}); err != nil {
			t.Fatal(err)
		}
	}
	if err := DB.Create(&StatsWords{ID: 1, Word: "ободранное", ShortWord: StemmerRu.Stem("ободранное")}).Error; err != nil {
		t.Fatal(err)
	}
	today := GetStartOfDay()
	for i, n := range []int64{58000, 1, 1, 2} {
		day := today - int64(i)*86400
		if err := statsAdd(4, day, 1, n); err != nil {
			t.Fatal(err)
		}
		if err := statsAdd(3, day, 1234567, 1200); err != nil {
			t.Fatal(err)
		}
	}
	if err := StatsTop(bot, testContext(bot, "/stats word ОБОДРАННЫЙ", testUser(42))); err != nil {
		t.Fatal(err)
	}
	calls := client.callsFor("sendMessage")
	if len(calls) != 1 {
		t.Fatalf("calls=%d", len(calls))
	}
	eph, _ := calls[0].Params["ephemeral_message_parameters"].(*gotgbot.EphemeralMessageParameters)
	if eph == nil || eph.ReceiverUserId != 42 {
		t.Fatal("expected caller-only report")
	}
	text := calls[0].Params["text"].(string)
	for _, want := range []string{"Словоформа: <code>ободранное</code>", "Основа: <code>ободра</code>", "7 дней: 58004", "Употреблений: 58004", "После сглаживания: 14", "Дней с упоминаниями: 4", "Медиана за активный день: 1.5", "Максимум за день: 58000", "Дней с коррекцией: 1", time.Unix(today, 0).Format("02.01.2006"), "58000 → 10", "сообщений: 1200", "сглажен пик"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q: %s", want, text)
		}
	}
	if strings.Contains(text, "1234567") || len(client.callsFor("getChatMember")) != 0 {
		t.Fatal("unexpected user data or admin lookup")
	}
	top, err := rankedWords(&DB, "stat_type = ?", []any{4})
	if err != nil || len(top) != 1 || top[0].Total != 14 {
		t.Fatalf("top mismatch: %+v %v", top, err)
	}
	var raw int64
	if err := DB.Model(&Stats{}).Where("stat_type=4").Select("SUM(count)").Scan(&raw).Error; err != nil || raw != 58004 {
		t.Fatalf("raw total: %d %v", raw, err)
	}
}

func TestWordReportBoundaries(t *testing.T) {
	bot, client := setupTestEnv(t)
	for _, tc := range []struct{ cmd, want string }{
		{"/stats word", "Укажите одно слово"}, {"/stats word два слова", "Укажите одно слово"}, {"/stats word https://t.me/abc", "Укажите одно слово"}, {"/stats word ---", "Укажите одно слово"}, {"/stats word незнакомое", "пока нет данных"},
	} {
		client.clearCalls()
		if err := StatsTop(bot, testContext(bot, tc.cmd, testUser(42))); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(client.sentTexts(), ""); !strings.Contains(got, tc.want) {
			t.Fatalf("%s: %s", tc.cmd, got)
		}
	}
	var n int64
	if err := DB.Model(&StatsWords{}).Count(&n).Error; err != nil || n != 0 {
		t.Fatal("unknown word created a dictionary entry")
	}
	// Access must be checked before querying even when the database is unavailable.
	if err := DB.Migrator().DropTable(&Stats{}); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"private", "supergroup"} {
		client.clearCalls()
		ctx := testContext(bot, "/stats word игра", testUser(42))
		ctx.Message.Chat.Id = -999
		ctx.Message.Chat.Type = kind
		if err := StatsTop(bot, ctx); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(client.sentTexts(), ""); !strings.Contains(got, "только в основном чате") {
			t.Fatal(got)
		}
	}
}

func TestWordReportDistributedSpikes(t *testing.T) {
	var days []wordDay
	for range 10 {
		days = append(days, wordDay{Uses: 9800, Messages: 12000})
	}
	for range 131 {
		days = append(days, wordDay{Uses: 1, Messages: 12000})
	}
	got := formatWordReport("пример", wordReport{days: days}, time.Now())
	if strings.Count(got, " → 9800") != 10 || !strings.Contains(got, "После сглаживания: 98131") || !strings.Contains(got, "малая доля в истории") || !strings.Contains(got, "(10): 99.9%") {
		t.Fatal(got)
	}
}

func TestWordHistoryCalendar(t *testing.T) {
	loc := time.FixedZone("MSK", 3*3600)
	now := time.Date(2026, 1, 5, 17, 11, 0, 0, loc)
	today := time.Date(2026, 1, 5, 0, 0, 0, 0, loc)
	report := wordReport{stored: "<test>", stem: "a&b"}
	for _, v := range [][2]int{
		{90, 512}, {89, 256}, {30, 128}, {29, 64}, {21, 32}, {20, 16}, {19, 8}, {7, 4}, {6, 2}, {0, 1},
	} {
		report.days = append(report.days, wordDay{DayTimestamp: today.AddDate(0, 0, -v[0]).Unix(), Uses: int64(v[1])})
	}
	var b strings.Builder
	writeWordHistory(&b, report, now)
	for _, want := range []string{"&lt;test&gt;", "a&amp;b", "Первое упоминание: 07.10.2025", "Последнее упоминание: 05.01.2026", "7 дней: 3", "30 дней: 127", "90 дней: 511", "2025 год: 1022", "2026 год: 1", "До этой даты: 992", "В этот день: 16", "Позже: 15"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("missing %q: %s", want, b.String())
		}
	}
}

func TestWordHistoryUnsortedDates(t *testing.T) {
	loc := time.UTC
	report := wordReport{}
	for _, year := range []int{2025, 2023, 2026, 2025} {
		report.days = append(report.days, wordDay{DayTimestamp: time.Date(year, 2, 1, 0, 0, 0, 0, loc).Unix(), Uses: 10})
	}
	var b strings.Builder
	writeWordHistory(&b, report, time.Date(2026, 12, 19, 12, 0, 0, 0, loc))
	for _, want := range []string{"Первое упоминание: 01.02.2023", "Последнее упоминание: 01.02.2026", "2024 год: 0", "2025 год: 20", "90 дней: 0"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("missing %q: %s", want, b.String())
		}
	}
}
