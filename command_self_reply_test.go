package main

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

func TestSelfReplyCommandsRejectCurrentBot(t *testing.T) {
	for _, command := range []struct {
		name string
		run  func(*gotgbot.Bot, *ext.Context) error
	}{{"quote", Quote}, {"khaleesi", Khaleesi}} {
		for _, chatType := range []string{"group", "supergroup", "private"} {
			for _, requesterID := range []int64{42, 100} {
				t.Run(command.name+"/"+chatType+"/"+strconv.FormatInt(requesterID, 10), func(t *testing.T) {
					bot, client := setupTestEnv(t)
					// Use a different runtime ID and no username or bot flag: identity
					// must come from the supplied bot, not a hardcoded ID or handle.
					bot.Id = 987654
					source := testMessage("", &gotgbot.User{Id: bot.Id})
					source.Caption = "Текст самого бота"
					ctx := testReplyContext(bot, "/"+command.name+" debug", testUser(requesterID), source)
					ctx.Message.Chat.Type = chatType
					if chatType == "private" {
						ctx.Message.Chat.Id = requesterID
					}
					// Even an invalid native selection must hit the identity guard first.
					ctx.Message.Quote = &gotgbot.TextQuote{Text: "Не из сообщения"}
					if err := command.run(bot, ctx); err != nil {
						t.Fatal(err)
					}
					calls := client.callsFor("sendMessage")
					if len(calls) != 1 || calls[0].Params["text"] != "Ты ПОПАл, на Завтработа это не действует" || calls[0].Params["chat_id"] != ctx.EffectiveChat.Id {
						t.Fatalf("wrong refusal: %+v", calls)
					}
					eph, _ := calls[0].Params["ephemeral_message_parameters"].(*gotgbot.EphemeralMessageParameters)
					if chatType == "private" {
						if eph != nil {
							t.Fatal("private chat used group-only ephemeral parameters")
						}
					} else if eph == nil || eph.ReceiverUserId != requesterID {
						t.Fatalf("refusal was not requester-only: %+v", calls[0].Params)
					}
					if len(client.Calls) != 1 {
						t.Fatalf("blocked command performed extra work: %+v", client.Calls)
					}
				})
			}
		}
	}
}

func TestSelfReplyCommandsAllowOtherAuthors(t *testing.T) {
	for _, command := range []string{"quote", "khaleesi"} {
		for _, author := range []string{"user", "other bot", "forwarded from current bot", "channel"} {
			t.Run(command+"/"+author, func(t *testing.T) {
				bot, client := setupTestEnv(t)
				source := testMessage("Текст другого автора", testUser(77))
				// Matching the username alone must never trigger the guard.
				source.From.Username = bot.Username
				switch author {
				case "other bot":
					source.From.IsBot = true
				case "forwarded from current bot":
					source.ForwardOrigin = gotgbot.MessageOriginUser{Date: source.Date, SenderUser: bot.User}
				case "channel":
					source.From = nil
					source.SenderChat = &gotgbot.Chat{Id: -123, Type: "channel", Title: "Канал"}
				}
				ctx := testReplyContext(bot, "/"+command, testUser(42), source)
				if command == "quote" {
					if err := Quote(bot, ctx); err != nil {
						t.Fatal(err)
					}
					if len(client.callsFor("sendPhoto")) != 1 {
						t.Fatal("other author's quote was blocked")
					}
				} else {
					if err := Khaleesi(bot, ctx); err != nil {
						t.Fatal(err)
					}
					texts := client.sentTexts()
					if len(texts) != 1 || !strings.Contains(texts[0], "По просьбе") {
						t.Fatalf("other author's text was blocked: %q", texts)
					}
				}
			})
		}
	}
}

func TestSelfReplyCommandsThroughDispatcher(t *testing.T) {
	for _, command := range []string{"quote", "khaleesi"} {
		for _, failNotice := range []bool{false, true} {
			name := command
			if failNotice {
				name += "/delivery failure"
			}
			t.Run(name, func(t *testing.T) {
				bot, client := setupTestEnv(t)
				Config.AntiSpamCount = 100
				if failNotice {
					client.setError("sendMessage", errors.New("notice delivery failed"))
				}
				dispatcher := newBotDispatcher()
				registerBotHandlers(dispatcher)
				msg := testMessage("/"+command+"@"+bot.Username, testUser(42))
				msg.ReplyToMessage = testMessage("Сообщение бота", &bot.User)
				if command == "khaleesi" {
					msg.MessageId = 0
					msg.EphemeralMessageId = 456
				}
				processTestUpdate(t, dispatcher, bot, &gotgbot.Update{UpdateId: 1000, Message: msg})
				calls := client.callsFor("sendMessage")
				want := 1
				if failNotice {
					want = 2 // Original notice and the dispatcher's private error report.
				}
				if len(calls) != want || calls[0].Params["text"] != selfReplyNotice {
					t.Fatalf("wrong refusal attempts: %+v", calls)
				}
				for _, call := range calls {
					eph, _ := call.Params["ephemeral_message_parameters"].(*gotgbot.EphemeralMessageParameters)
					if eph == nil || eph.ReceiverUserId != 42 || call.Params["chat_id"] != msg.Chat.Id {
						t.Fatalf("notice/error escaped requester: %+v", call.Params)
					}
				}
				for _, method := range []string{"sendPhoto", "getUserProfilePhotos", "deleteMessage", "deleteEphemeralMessage"} {
					if len(client.callsFor(method)) != 0 {
						t.Fatalf("blocked command called %s", method)
					}
				}
			})
		}
	}
}
