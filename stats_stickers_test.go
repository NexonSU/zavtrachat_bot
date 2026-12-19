package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestStickerStats(t *testing.T)         { checkStickerStats(t, false) }
func TestStickerStatsPostgres(t *testing.T) { checkStickerStats(t, true) }

func checkStickerStats(t *testing.T, pg bool) {
	bot, client := setupTestEnv(t)
	if pg {
		db, err := gorm.Open(postgres.Open(isolatedPostgresDSN(t)), &gorm.Config{})
		if err != nil {
			t.Fatal(err)
		}
		closeTestDB(t, db)
		DB = *db
		if err := DB.AutoMigrate(&Stats{}, &StatsSticker{}, &gotgbot.User{}); err != nil {
			t.Fatal(err)
		}
	}
	Config.Chat = -1001234567890
	client.setResult("getStickerSet", json.RawMessage(`{"name":"Cats","title":"Cats & <Dogs>"}`))
	top := func(cmd string) string {
		t.Helper()
		client.clearCalls()
		ctx := testContext(bot, "/stats "+cmd, testUser(42))
		ctx.Message.Chat.Id = Config.Chat
		if err := StatsTop(bot, ctx); err != nil {
			t.Fatal(err)
		}
		return strings.Join(client.sentTexts(), "")
	}
	if got := top("stickers"); !strings.Contains(got, "Пока нет") {
		t.Fatal(got)
	}
	for _, item := range []struct {
		id        int64
		key, pack string
	}{
		{22, "a", "Cats"}, {21, "a", "Cats"}, {23, "b", "Cats"}, {24, "c", ""},
	} {
		ctx := testContext(bot, "", testUser(42))
		ctx.Message.Chat.Id = Config.Chat
		ctx.Message.MessageId = item.id
		ctx.Message.Sticker = &gotgbot.Sticker{FileUniqueId: item.key, FileId: item.key + "file", SetName: item.pack, Emoji: "😺", IsVideo: item.key == "b", IsAnimated: item.key == "c"}
		if err := OnText(bot, ctx); err != nil {
			t.Fatal(err)
		}
	}
	got := top("stickers day")
	for _, want := range []string{"https://t.me/c/1234567890/22", "/23\"", "/24\"", "https://t.me/addstickers/Cats", "Cats &amp; &lt;Dogs&gt;", "— 2 раза"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s: %s", want, got)
		}
	}
	if strings.Contains(got, "😺") || strings.Contains(got, "/21\"") || strings.Count(got, "addstickers") != 2 || len(client.callsFor("getStickerSet")) != 1 {
		t.Fatal(got)
	}
	var a StatsSticker
	if err := DB.Where("file_unique_id = ?", "a").First(&a).Error; err != nil {
		t.Fatal(err)
	}
	for i, age := range []int64{3, 8} {
		if err := statsAdd(stickerStatType, GetStartOfDay()-age*86400, a.ID, int64(i+1)); err != nil {
			t.Fatal(err)
		}
	}
	for cmd, want := range map[string]string{"stickerpacks day": "3 раза", "stickerpacks week": "4 раза", "stickerpacks": "6 раз"} {
		got := top(cmd)
		if !strings.Contains(got, want) || strings.Count(got, "addstickers") != 1 || strings.Contains(got, "t.me/c/") || len(client.callsFor("getStickerSet")) != 0 {
			t.Fatal(got)
		}
	}
	var messages Stats
	if err := DB.Where("stat_type = 3 AND context_id = 42").First(&messages).Error; err != nil || messages.Count != 4 {
		t.Fatalf("%v %v", messages, err)
	}
}

func TestStickerStatsTitleFallback(t *testing.T) {
	bot, client := setupTestEnv(t)
	client.setResult("getStickerSet", json.RawMessage("null"))
	msg := &gotgbot.Message{MessageId: 123, Sticker: &gotgbot.Sticker{FileUniqueId: "uid", SetName: "Fallback_123"}}
	if err := recordStatsSticker(&DB, msg, GetStartOfDay(), nil); err != nil {
		t.Fatal(err)
	}
	if err := StatsTop(bot, testContext(bot, "/stats stickerpacks", testUser(42))); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(client.sentTexts(), ""); !strings.Contains(got, `href="https://t.me/addstickers/Fallback_123">Fallback_123</a>`) {
		t.Fatal(got)
	}
}

func TestStickerStatsRollback(t *testing.T) {
	setupTestEnv(t)
	if err := DB.Migrator().DropTable(&Stats{}); err != nil {
		t.Fatal(err)
	}
	msg := &gotgbot.Message{MessageId: 123, Sticker: &gotgbot.Sticker{FileUniqueId: "uid"}}
	if err := recordStatsSticker(&DB, msg, GetStartOfDay(), nil); err == nil {
		t.Fatal("missing error")
	}
	var n int64
	if err := DB.Model(&StatsSticker{}).Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("dictionary not rolled back %d %v", n, err)
	}
}
