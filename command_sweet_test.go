package main

import (
	"bytes"
	"image/png"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
)

func TestSweetExhaustedBudgetIsPrivateAndSeparateFromQuote(t *testing.T) {
	bot, client := setupTestEnv(t)
	now := time.Now()
	for i := range 5 {
		left, _, err := reserveCard(now, "sweet_budgets", 5)
		if err != nil || left != 4-i {
			t.Fatalf("reservation %d: remaining %d, error %v", i, left, err)
		}
	}
	quoteCtx := testReplyContext(bot, "/quote", testUser(42), testMessage("Привет, хорошего дня!", testUser(77)))
	if err := Quote(bot, quoteCtx); err != nil {
		t.Fatal(err)
	}
	if len(client.callsFor("sendPhoto")) != 1 {
		t.Fatal("exhausted /sweet prevented /quote")
	}
	client.clearCalls()
	ctx := testReplyContext(bot, "/sweet", testUser(42), testMessage("Привет!", testUser(77)))
	if err := Sweet(bot, ctx); err != nil {
		t.Fatal(err)
	}
	calls := client.callsFor("sendMessage")
	if len(calls) != 1 {
		t.Fatalf("expected a limit notice: %v", calls)
	}
	notice, _ := calls[0].Params["text"].(string)
	eph, _ := calls[0].Params["ephemeral_message_parameters"].(*gotgbot.EphemeralMessageParameters)
	if !strings.Contains(notice, "Лимит открыток /sweet в час исчерпан") || eph == nil || eph.ReceiverUserId != 42 {
		t.Fatalf("wrong limit notice: %q, %+v", notice, eph)
	}
	if len(client.callsFor("sendPhoto")) != 0 || len(client.callsFor("getUserProfilePhotos")) != 0 || len(client.callsFor("deleteMessage")) != 0 {
		t.Fatal("exhausted /sweet started rendering or deleted the command")
	}
	left, _, err := reserveCard(now.Add(time.Hour), "sweet_budgets", 5)
	if err != nil || left != 4 {
		t.Fatalf("next hour: remaining %d, error %v", left, err)
	}
}

func TestSweetSendsRandomStyle(t *testing.T) {
	bot, client := setupTestEnv(t)
	var sent []byte
	client.Observe = func(method string, params map[string]any) {
		if method == "sendPhoto" {
			if file, ok := params["photo"].(*gotgbot.FileReader); ok {
				sent, _ = io.ReadAll(file.Data)
			}
		}
	}
	reply := testMessage("Привет!", testUser(77))
	ctx := testReplyContext(bot, "/sweet", testUser(42), reply)
	if err := Sweet(bot, ctx); err != nil {
		t.Fatal(err)
	}
	card, err := png.DecodeConfig(bytes.NewReader(sent))
	if err != nil || card.Width != 1200 || card.Height != 1200 {
		t.Fatalf("invalid photo: %+v, %v", card, err)
	}
	calls := client.callsFor("sendPhoto")
	if len(calls) != 1 {
		t.Fatal("expected one card")
	}
	params, _ := calls[0].Params["reply_parameters"].(*gotgbot.ReplyParameters)
	if params == nil || params.MessageId != reply.MessageId {
		t.Fatal("card must reply to the original message")
	}
	if len(client.callsFor("deleteMessage")) != 1 {
		t.Fatal("successful command was not cleaned up")
	}
}
