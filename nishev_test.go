package main

import (
	"bytes"
	"image"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
)

func TestNishevRepliesWithReplacedRoot(t *testing.T) {
	bot, client := setupTestEnv(t)
	oldBudget := nishevReplies.last
	t.Cleanup(func() { nishevReplies.last = oldBudget })

	animals, err := loadNishevAnimals()
	if err != nil {
		t.Fatal(err)
	}
	if len(animals) != 4 {
		t.Fatalf("embedded animals = %d, want 4", len(animals))
	}

	for _, tc := range []struct {
		name, text, caption string
		captionEntities     []gotgbot.MessageEntity
		quote               string
		position            int64
		quoteEntities       []gotgbot.MessageEntity
		replyText           string
	}{
		{name: "plain text", text: "это такая нишевость", quote: "нишевость", position: 10, replyText: "хуишевость"},
		{name: "bare word", text: "нишев", quote: "нишев", replyText: "хуишев"},
		{name: "uppercase", text: "НИШЕВОСТЬ это великое", quote: "НИШЕВОСТЬ", replyText: "ХУИШЕВОСТЬ"},
		{name: "capitalized", text: "Нишев пришёл", quote: "Нишев", replyText: "Хуишев"},
		{name: "punctuation around", text: "какая нишевость! просто вау", quote: "нишевость", position: 6, replyText: "хуишевость"},
		{name: "inside a longer word", text: "аннишевость", quote: "аннишевость", replyText: "анхуишевость"},
		{name: "first matching word", text: "😎 Нишевый и нишевая", quote: "Нишевый", position: 3, replyText: "Хуишевый"},
		{
			name: "formatted media caption", caption: "Я нишевость видел.",
			captionEntities: []gotgbot.MessageEntity{{Type: "bold", Offset: 0, Length: 11}},
			quote:           "нишевость", position: 2,
			quoteEntities: []gotgbot.MessageEntity{{Type: "bold", Offset: 0, Length: 9}},
			replyText:     "хуишевость",
		},
		{name: "no whole word", text: "нишевость_123"},
		{name: "no root", text: "низшев и нишео"},
		{name: "noun forms", text: "ниша, нишу, в нише"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nishevReplies.last = [3]time.Time{}
			client.clearCalls()
			msg := testMessage(tc.text, testUser(42))
			msg.Chat.Type = "supergroup"
			msg.MessageThreadId = 123
			msg.Caption = tc.caption
			msg.CaptionEntities = tc.captionEntities

			replyNishev(bot, msg)

			if n := len(client.callsFor("sendMessage")); n != 0 {
				t.Fatalf("unexpected plain text replies: %d", n)
			}
			calls := client.callsFor("sendPhoto")
			if tc.quote == "" {
				if len(calls) != 0 {
					t.Fatalf("sendPhoto calls = %d, want 0", len(calls))
				}
				return
			}
			if len(calls) != 1 {
				t.Fatalf("sendPhoto calls = %d, want 1", len(calls))
			}
			params := calls[0].Params
			photo, ok := params["photo"].(*gotgbot.FileReader)
			if !ok || params["message_thread_id"] != msg.MessageThreadId {
				t.Fatalf("unexpected photo or topic in sendPhoto: %v", params)
			}
			sent, err := io.ReadAll(photo.Data)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.ContainsFunc(animals, func(animal image.Image) bool {
				want, err := renderNishevCard(tc.replyText, animal)
				if err != nil {
					t.Fatal(err)
				}
				return bytes.Equal(sent, want)
			}) {
				t.Fatalf("sent photo did not match a card with %q", tc.replyText)
			}
			reply, ok := params["reply_parameters"].(*gotgbot.ReplyParameters)
			if !ok || reply.MessageId != msg.MessageId || reply.Quote != tc.quote || reply.QuotePosition != tc.position || !slices.Equal(reply.QuoteEntities, tc.quoteEntities) {
				t.Fatalf("reply = %+v, want message %d, quote %q at %d with entities %v", reply, msg.MessageId, tc.quote, tc.position, tc.quoteEntities)
			}
		})
	}
}

func TestNishevReplyBudget(t *testing.T) {
	bot, client := setupTestEnv(t)
	oldBudget := nishevReplies.last
	t.Cleanup(func() { nishevReplies.last = oldBudget })

	now := time.Now()
	// Three replies already inside the hour: the next trigger is suppressed.
	nishevReplies.last = [3]time.Time{now.Add(-30 * time.Minute), now.Add(-20 * time.Minute), now.Add(-10 * time.Minute)}
	msg := testMessage("нишевость", testUser(42))
	msg.Chat.Type = "supergroup"
	replyNishev(bot, msg)
	if n := len(client.callsFor("sendPhoto")); n != 0 {
		t.Fatalf("sendPhoto calls within the budget = %d, want 0", n)
	}

	// Once the oldest reply is older than an hour, the trigger fires again.
	nishevReplies.last = [3]time.Time{now.Add(-2 * time.Hour), now.Add(-20 * time.Minute), now.Add(-10 * time.Minute)}
	client.clearCalls()
	replyNishev(bot, msg)
	if n := len(client.callsFor("sendPhoto")); n != 1 {
		t.Fatalf("sendPhoto calls after the window = %d, want 1", n)
	}
}

func TestNishevLongWordUsesTextReply(t *testing.T) {
	bot, client := setupTestEnv(t)
	oldBudget := nishevReplies.last
	t.Cleanup(func() { nishevReplies.last = oldBudget })
	nishevReplies.last = [3]time.Time{}

	prefix := strings.Repeat("а", 200)
	msg := testMessage(prefix+"нишевый", testUser(42))
	replyNishev(bot, msg)

	calls := client.callsFor("sendMessage")
	if len(client.callsFor("sendPhoto")) != 0 || len(calls) != 1 || calls[0].Params["text"] != prefix+"хуишевый" {
		t.Fatal("expected a complete plain text reply for a word that does not fit on the card")
	}
}
