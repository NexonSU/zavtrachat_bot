package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

func TestRestrictionMentions(t *testing.T) {
	bot, client := setupTestEnv(t)
	seedUser(86400, "other", "Другой")
	for _, tc := range []struct {
		command, label, suffix string
		seconds                int64
	}{
		{"/ban", "86400", "", 86400},
		{"/mute", "😺 Анна Иванова", " 600", 600},
		{"/ban", "Алексей 2", "\t3600", 3600},
		{"/mute", "Кот <&>", " 61 ", 61},
	} {
		for _, caption := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/caption_%t", tc.label, caption), func(t *testing.T) {
				client.clearCalls()
				prefix := tc.command + "@testbot  "
				ctx := testContext(bot, prefix+tc.label+tc.suffix, testUser(100))
				msg := ctx.Message
				msg.Entities = []gotgbot.MessageEntity{
					{Type: "bot_command", Length: int64(len(prefix) - 2)},
					{Type: "text_mention", Offset: int64(len(prefix)), Length: int64(betTextUnits(tc.label)), User: &gotgbot.User{Id: 777, FirstName: tc.label}},
				}
				if caption {
					msg.Caption, msg.CaptionEntities = msg.Text, msg.Entities
					msg.Text, msg.Entities = "", nil
				}
				handle, method := Mute, "restrictChatMember"
				if tc.command == "/ban" {
					handle, method = Ban, "banChatMember"
				}
				start := time.Now()
				if err := handle(bot, ctx); err != nil {
					t.Fatal(err)
				}
				calls := client.callsFor(method)
				if len(calls) != 1 || calls[0].Params["user_id"] != int64(777) {
					t.Fatalf("wrong restriction target: %+v", calls)
				}
				assertUntilDate(t, calls[0].Params, start.Add(time.Duration(tc.seconds)*time.Second))
				if texts := client.sentTexts(); len(texts) != 1 || !strings.Contains(texts[0], formatDuration(tc.seconds)) || strings.Contains(texts[0], "<&>") {
					t.Errorf("unexpected restriction notice: %q", texts)
				}
			})
		}
	}
}

func TestAmbiguousCommandTarget(t *testing.T) {
	bot, client := setupTestEnv(t)
	seedUser(600, "other", "Другой")
	seedUser(601, "Other", "Старый ник")
	mention := func(offset, length int64) gotgbot.MessageEntity {
		return gotgbot.MessageEntity{Type: "text_mention", Offset: offset, Length: length, User: testUser(777)}
	}
	for name, msg := range map[string]gotgbot.Message{
		"unknown with trailing mention": {Text: "/kick @missing Кот", Entities: []gotgbot.MessageEntity{mention(15, 3)}},
		"ID with trailing mention":      {Caption: "/ban 600 60 Кот", CaptionEntities: []gotgbot.MessageEntity{mention(12, 3)}},
		"two mentions":                  {Text: "/mute Кот 600", Entities: []gotgbot.MessageEntity{mention(6, 3), mention(10, 3)}},
		"split emoji":                   {Text: "/mute 😺 600", Entities: []gotgbot.MessageEntity{mention(6, 1)}},
		"partial token":                 {Text: "/mute 600", Entities: []gotgbot.MessageEntity{mention(6, 2)}},
		"past end":                      {Text: "/mute 600", Entities: []gotgbot.MessageEntity{mention(6, 8)}},
		"missing entity user":           {Text: "/mute 600", Entities: []gotgbot.MessageEntity{{Type: "text_mention", Offset: 6, Length: 3}}},
		"reply and mention":             {Text: "/mute 600", ReplyToMessage: testMessage("hi", testUser(555)), Entities: []gotgbot.MessageEntity{mention(6, 3)}},
		"reply and username":            {Text: "/mute @other", ReplyToMessage: testMessage("hi", testUser(555))},
		"no author":                     {Text: "/mute 600", ReplyToMessage: &gotgbot.Message{}},
		"channel placeholder":           {Text: "/mute 600", ReplyToMessage: &gotgbot.Message{SenderChat: &gotgbot.Chat{Id: -42}, From: testUser(888)}},
		"reassigned username":           {Text: "/mute @other 600"},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := testContext(bot, msg.Text, testUser(100))
			ctx.Message.Entities, ctx.Message.ReplyToMessage = msg.Entities, msg.ReplyToMessage
			ctx.Message.Caption, ctx.Message.CaptionEntities = msg.Caption, msg.CaptionEntities
			handle := Mute
			if strings.HasPrefix(msg.GetText(), "/kick") {
				handle = Kick
			}
			if strings.HasPrefix(msg.GetText(), "/ban") {
				handle = Ban
			}
			if err := handle(bot, ctx); err == nil {
				t.Error("expected a target or argument error")
			}
			if len(client.callsFor("restrictChatMember"))+len(client.callsFor("banChatMember")) != 0 {
				t.Fatal("sent a restriction for ambiguous arguments")
			}
		})
	}
}

func TestRestrictionDuration(t *testing.T) {
	bot, client := setupTestEnv(t)
	reply := testMessage("hi", testUser(555))
	for _, input := range []string{"-60", "0", "29", "30", "59", "31622401", "1h", "600 60", "9223372036854775808"} {
		t.Run(input, func(t *testing.T) {
			for command, handle := range map[string]func(*gotgbot.Bot, *ext.Context) error{"/ban": Ban, "/mute": Mute} {
				if err := handle(bot, testReplyContext(bot, command+" "+input, testUser(100), reply)); err == nil {
					t.Errorf("accepted invalid duration %q", input)
				}
			}
			if len(client.callsFor("restrictChatMember"))+len(client.callsFor("banChatMember")) != 0 {
				t.Error("sent a restriction for invalid duration")
			}
		})
	}
	for input, want := range map[string]int64{"": 86400, "60": 60, "31622400": 31622400} {
		user, seconds, err := restrictionTarget(testReplyContext(bot, "/mute "+input, testUser(100), reply).Message)
		if err != nil || user.Id != 555 || seconds != want {
			t.Errorf("reply duration %q: target=%d seconds=%d err=%v", input, user.Id, seconds, err)
		}
	}
}
