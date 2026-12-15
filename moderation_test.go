package main

import (
	"strings"
	"testing"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
)

// assertUntilDate checks that a restriction until_date param is close to the
// expected unix time (handlers compute it with time.Now()).
func assertUntilDate(t *testing.T, params map[string]any, want time.Time) {
	t.Helper()
	until, ok := params["until_date"].(int64)
	if !ok {
		t.Errorf("until_date param missing or not an int64: %v", params["until_date"])
		return
	}
	diff := time.Until(time.Unix(until, 0)) - time.Until(want)
	if diff < -5*time.Second || diff > 5*time.Second {
		t.Errorf("until_date = %v, want ~%v", time.Unix(until, 0).Format(time.RFC3339), want.Format(time.RFC3339))
	}
}

func TestBan(t *testing.T) {
	bot, client := setupTestEnv(t)

	// Non-admin -> Denied.
	if err := Ban(bot, testContext(bot, "/ban 777", testUser(42))); err != nil {
		t.Fatalf("Ban (non-admin): %v", err)
	}
	if texts := client.sentTexts(); len(texts) != 1 || texts[0] != "нет" {
		t.Errorf("Ban (non-admin) sent %q, want Nope text", texts)
	}

	// Usage message.
	client.Calls = nil
	if err := Ban(bot, testContext(bot, "/ban", testUser(100))); err != nil {
		t.Fatalf("Ban (usage): %v", err)
	}
	texts := client.sentTexts()
	if len(texts) != 1 || !strings.Contains(texts[0], "Пример использования") {
		t.Errorf("Ban (usage) sent %q, want usage message", texts)
	}

	// Ban via reply: default 24h restriction.
	client.Calls = nil
	replyTo := testMessage("сообщение", &targetUser)
	if err := Ban(bot, testReplyContext(bot, "/ban", testUser(100), replyTo)); err != nil {
		t.Fatalf("Ban (reply): %v", err)
	}
	calls := client.callsFor("banChatMember")
	if len(calls) != 1 {
		t.Fatalf("Ban (reply): banChatMember calls = %d, want 1", len(calls))
	}
	assertUntilDate(t, calls[0].Params, time.Now().Add(24*time.Hour))
	texts = client.sentTexts()
	if len(texts) != 1 || !strings.Contains(texts[0], "забанен до") {
		t.Errorf("Ban (reply) sent %q, want ban message with deadline", texts)
	}

	// Ban by argument: the target ID must not be mistaken for a duration.
	seedUser(777, "target", "Цель")
	client.Calls = nil
	if err := Ban(bot, testContext(bot, "/ban 777", testUser(100))); err != nil {
		t.Fatalf("Ban (arg): %v", err)
	}
	calls = client.callsFor("banChatMember")
	if len(calls) != 1 {
		t.Fatalf("Ban (arg): banChatMember calls = %d, want 1", len(calls))
	}
	assertUntilDate(t, calls[0].Params, time.Now().Add(24*time.Hour))

	// Ban by argument with an explicit duration.
	client.Calls = nil
	if err := Ban(bot, testContext(bot, "/ban 777 3600", testUser(100))); err != nil {
		t.Fatalf("Ban (arg+time): %v", err)
	}
	calls = client.callsFor("banChatMember")
	if len(calls) != 1 {
		t.Fatalf("Ban (arg+time): banChatMember calls = %d, want 1", len(calls))
	}
	assertUntilDate(t, calls[0].Params, time.Now().Add(3600*time.Second))
}

func TestKick(t *testing.T) {
	bot, client := setupTestEnv(t)

	// Non-admin -> Denied.
	if err := Kick(bot, testContext(bot, "/kick 777", testUser(42))); err != nil {
		t.Fatalf("Kick (non-admin): %v", err)
	}
	if texts := client.sentTexts(); len(texts) != 1 || texts[0] != "нет" {
		t.Errorf("Kick (non-admin) sent %q, want Nope text", texts)
	}

	// Usage message.
	client.Calls = nil
	if err := Kick(bot, testContext(bot, "/kick", testUser(100))); err != nil {
		t.Fatalf("Kick (usage): %v", err)
	}
	texts := client.sentTexts()
	if len(texts) != 1 || !strings.Contains(texts[0], "Пример использования") {
		t.Errorf("Kick (usage) sent %q, want usage message", texts)
	}

	// Kick via reply: ban + unban (kick while allowing rejoin).
	client.Calls = nil
	replyTo := testMessage("сообщение", &targetUser)
	if err := Kick(bot, testReplyContext(bot, "/kick", testUser(100), replyTo)); err != nil {
		t.Fatalf("Kick: %v", err)
	}
	if n := len(client.callsFor("banChatMember")); n != 1 {
		t.Errorf("Kick: banChatMember calls = %d, want 1", n)
	}
	if n := len(client.callsFor("unbanChatMember")); n != 1 {
		t.Errorf("Kick: unbanChatMember calls = %d, want 1", n)
	}
	texts = client.sentTexts()
	if len(texts) != 1 || !strings.Contains(texts[0], "исключен") {
		t.Errorf("Kick sent %q, want kick message", texts)
	}
}

func TestKickUnbanFailure(t *testing.T) {
	bot, client := setupTestEnv(t)
	ctx := testReplyContext(bot, "/kick", testUser(100), testMessage("hi", &targetUser))
	client.setResult("unbanChatMember", []byte("false"))
	start := time.Now()
	if err := Kick(bot, ctx); err == nil {
		t.Fatal("expected an error for failed unban")
	}
	bans := client.callsFor("banChatMember")
	if len(bans) != 1 || len(client.sentTexts()) != 0 {
		t.Fatalf("unexpected kick result: %v %q", bans, client.sentTexts())
	}
	assertUntilDate(t, bans[0].Params, start.Add(time.Minute))

	client.clearCalls()
	client.setResult("banChatMember", []byte("false"))
	if err := Kick(bot, ctx); err == nil || len(client.callsFor("unbanChatMember")) != 0 {
		t.Error("attempted to unban after a rejected ban")
	}
}

func TestMute(t *testing.T) {
	bot, client := setupTestEnv(t)

	// Non-admin -> Denied.
	if err := Mute(bot, testContext(bot, "/mute 777", testUser(42))); err != nil {
		t.Fatalf("Mute (non-admin): %v", err)
	}
	if texts := client.sentTexts(); len(texts) != 1 || texts[0] != "нет" {
		t.Errorf("Mute (non-admin) sent %q, want Nope text", texts)
	}

	// Mute via reply: default 24h restriction.
	client.Calls = nil
	replyTo := testMessage("сообщение", &targetUser)
	if err := Mute(bot, testReplyContext(bot, "/mute", testUser(100), replyTo)); err != nil {
		t.Fatalf("Mute (reply): %v", err)
	}
	calls := client.callsFor("restrictChatMember")
	if len(calls) != 1 {
		t.Fatalf("Mute (reply): restrictChatMember calls = %d, want 1", len(calls))
	}
	assertUntilDate(t, calls[0].Params, time.Now().Add(24*time.Hour))
	texts := client.sentTexts()
	if len(texts) != 1 || !strings.Contains(texts[0], "больше не может отправлять сообщения до") {
		t.Errorf("Mute (reply) sent %q, want mute message with deadline", texts)
	}
	// The default day of mute is counted into the mute-time stats (stat type 7).
	if got := muteSeconds(t, 777); got != 86400 {
		t.Errorf("Mute (reply): mute seconds = %d, want 86400", got)
	}

	// Mute by argument: the target ID must not be mistaken for a duration.
	seedUser(777, "target", "Цель")
	client.Calls = nil
	if err := Mute(bot, testContext(bot, "/mute 777", testUser(100))); err != nil {
		t.Fatalf("Mute (arg): %v", err)
	}
	calls = client.callsFor("restrictChatMember")
	if len(calls) != 1 {
		t.Fatalf("Mute (arg): restrictChatMember calls = %d, want 1", len(calls))
	}
	assertUntilDate(t, calls[0].Params, time.Now().Add(24*time.Hour))
	if got := muteSeconds(t, 777); got != 2*86400 {
		t.Errorf("Mute (arg): mute seconds = %d, want 172800", got)
	}

	// Mute by argument with an explicit duration.
	client.Calls = nil
	if err := Mute(bot, testContext(bot, "/mute 777 600", testUser(100))); err != nil {
		t.Fatalf("Mute (arg+time): %v", err)
	}
	calls = client.callsFor("restrictChatMember")
	if len(calls) != 1 {
		t.Fatalf("Mute (arg+time): restrictChatMember calls = %d, want 1", len(calls))
	}
	assertUntilDate(t, calls[0].Params, time.Now().Add(600*time.Second))
	if got := muteSeconds(t, 777); got != 2*86400+600 {
		t.Errorf("Mute (arg+time): mute seconds = %d, want 173400", got)
	}

	seedUser(86400000, "bystander", "Прохожий")
	client.Calls = nil
	if err := Mute(bot, testContext(bot, "/mute @missing 86400000", testUser(100))); err == nil {
		t.Error("Mute (unknown name + time): err = nil, want the not-found error")
	}
	if calls := client.callsFor("restrictChatMember"); len(calls) != 0 {
		t.Errorf("Mute (unknown name + time) restricted %v, want nobody", calls)
	}
	client.Calls = nil
	if err := Kick(bot, testContext(bot, "/kick @missing 86400000", testUser(100))); err == nil {
		t.Error("Kick (unknown name + extra word): err = nil, want the not-found error")
	}
	if calls := client.callsFor("banChatMember"); len(calls) != 0 {
		t.Errorf("Kick (unknown name + extra word) banned %v, want nobody", calls)
	}
}

func TestUnban(t *testing.T) {
	bot, client := setupTestEnv(t)

	// Non-admin -> Denied.
	if err := Unban(bot, testContext(bot, "/unban 777", testUser(42))); err != nil {
		t.Fatalf("Unban (non-admin): %v", err)
	}
	if texts := client.sentTexts(); len(texts) != 1 || texts[0] != "нет" {
		t.Errorf("Unban (non-admin) sent %q, want Nope text", texts)
	}

	// Usage message.
	client.Calls = nil
	if err := Unban(bot, testContext(bot, "/unban", testUser(100))); err != nil {
		t.Fatalf("Unban (usage): %v", err)
	}
	texts := client.sentTexts()
	if len(texts) != 1 || !strings.Contains(texts[0], "Пример использования") {
		t.Errorf("Unban (usage) sent %q, want usage message", texts)
	}

	// Unban via reply.
	client.Calls = nil
	replyTo := testMessage("сообщение", &targetUser)
	if err := Unban(bot, testReplyContext(bot, "/unban", testUser(100), replyTo)); err != nil {
		t.Fatalf("Unban: %v", err)
	}
	if calls := client.callsFor("unbanChatMember"); len(calls) != 1 || calls[0].Params["only_if_banned"] != true {
		t.Errorf("Unban: expected only_if_banned, got %+v", calls)
	}
	texts = client.sentTexts()
	if len(texts) != 1 || !strings.Contains(texts[0], "разбанен") {
		t.Errorf("Unban sent %q, want unban message", texts)
	}

	// Unbanning the bot itself -> animation easter egg instead.
	client.Calls = nil
	botMsg := testMessage("ботовское", &gotgbot.User{Id: Bot.Id, IsBot: true, FirstName: "Bot"})
	if err := Unban(bot, testReplyContext(bot, "/unban", testUser(100), botMsg)); err != nil {
		t.Fatalf("Unban (bot): %v", err)
	}
	if n := len(client.callsFor("sendAnimation")); n != 1 {
		t.Errorf("Unban (bot): sendAnimation calls = %d, want 1", n)
	}
	if n := len(client.callsFor("unbanChatMember")); n != 0 {
		t.Errorf("Unban (bot): unbanChatMember calls = %d, want 0", n)
	}
}

func TestUnmute(t *testing.T) {
	bot, client := setupTestEnv(t)

	// Non-admin -> Denied.
	if err := Unmute(bot, testContext(bot, "/unmute 777", testUser(42))); err != nil {
		t.Fatalf("Unmute (non-admin): %v", err)
	}
	if texts := client.sentTexts(); len(texts) != 1 || texts[0] != "нет" {
		t.Errorf("Unmute (non-admin) sent %q, want Nope text", texts)
	}

	// Usage message.
	client.Calls = nil
	if err := Unmute(bot, testContext(bot, "/unmute", testUser(100))); err != nil {
		t.Fatalf("Unmute (usage): %v", err)
	}
	texts := client.sentTexts()
	if len(texts) != 1 || !strings.Contains(texts[0], "Пример использования") {
		t.Errorf("Unmute (usage) sent %q, want usage message", texts)
	}

	// Unmute via reply: full permissions restored.
	client.Calls = nil
	replyTo := testMessage("сообщение", &targetUser)
	if err := Unmute(bot, testReplyContext(bot, "/unmute", testUser(100), replyTo)); err != nil {
		t.Fatalf("Unmute: %v", err)
	}
	calls := client.callsFor("restrictChatMember")
	if len(calls) != 1 {
		t.Fatalf("Unmute: restrictChatMember calls = %d, want 1", len(calls))
	}
	assertUntilDate(t, calls[0].Params, time.Now().Add(60*time.Second))
	texts = client.sentTexts()
	if len(texts) != 1 || !strings.Contains(texts[0], "снова может отправлять сообщения") {
		t.Errorf("Unmute sent %q, want unmute message", texts)
	}
}

func TestRevive(t *testing.T) {
	bot, client := setupTestEnv(t)

	// Non-admin -> Denied.
	if err := Revive(bot, testContext(bot, "/revive 777", testUser(42))); err != nil {
		t.Fatalf("Revive (non-admin): %v", err)
	}
	if texts := client.sentTexts(); len(texts) != 1 || texts[0] != "нет" {
		t.Errorf("Revive (non-admin) sent %q, want Nope text", texts)
	}

	// Revive via reply.
	client.Calls = nil
	replyTo := testMessage("сообщение", &targetUser)
	if err := Revive(bot, testReplyContext(bot, "/revive", testUser(100), replyTo)); err != nil {
		t.Fatalf("Revive: %v", err)
	}
	calls := client.callsFor("restrictChatMember")
	if len(calls) != 1 {
		t.Fatalf("Revive: restrictChatMember calls = %d, want 1", len(calls))
	}
	texts := client.sentTexts()
	if len(texts) != 1 || !strings.Contains(texts[0], "возродился в чате") {
		t.Errorf("Revive sent %q, want revive message", texts)
	}
}

func TestRestrictionRemovalVisibility(t *testing.T) {
	for _, name := range []string{"revive", "resurrect", "unmute", "unban"} {
		t.Run(name, func(t *testing.T) {
			bot, client := setupTestEnv(t)
			var cmd commandList
			for _, entry := range commandListConfig() {
				if entry.command.Command == name {
					cmd = entry
					break
				}
			}
			if cmd.response == nil {
				t.Fatal("command missing")
			}
			ctx := testReplyContext(bot, "/"+name, testUser(100), testMessage("text", &targetUser))
			ctx.Message.MessageId = 0
			ctx.Message.EphemeralMessageId = 17
			ctx.Message.MessageThreadId = 123
			ctx.Message.IsTopicMessage = true
			if err := cmd.response(bot, ctx); err != nil {
				t.Fatal(err)
			}
			calls := client.callsFor("sendMessage")
			if len(calls) != 1 {
				t.Fatalf("want one announcement, got %d", len(calls))
			}
			p := calls[0].Params
			if p["chat_id"] != ctx.Message.Chat.Id || p["message_thread_id"] != int64(123) ||
				p["ephemeral_message_parameters"] != nil || p["reply_parameters"] != nil {
				t.Errorf("want public announcement in original topic, got %v", p)
			}

			for _, userID := range []int64{100, 42} {
				client.Calls = nil
				if err := cmd.response(bot, testContext(bot, "/"+name, testUser(userID))); err != nil {
					t.Fatal(err)
				}
				calls = client.callsFor("sendMessage")
				if len(calls) != 1 {
					t.Fatalf("want one private response, got %d", len(calls))
				}
				eph, _ := calls[0].Params["ephemeral_message_parameters"].(*gotgbot.EphemeralMessageParameters)
				if eph == nil || eph.ReceiverUserId != userID {
					t.Errorf("usage or denial should be private to %d", userID)
				}
			}
		})
	}
}
