package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

func pmAlbumContext(bot *gotgbot.Bot, group string) *ext.Context {
	target := testMessage("альбом", testUser(777))
	target.MessageId, target.MediaGroupId = 61, group
	msg := testMessage("/topm", testUser(42))
	msg.Chat = gotgbot.Chat{Id: -100123, Type: "supergroup"}
	msg.ReplyToMessage = target
	return ext.NewContext(bot, &gotgbot.Update{Message: msg}, nil)
}

func seedPMAlbum(t *testing.T, group string, ids []int64) {
	t.Helper()
	ChatAlbumCache.mu.Lock()
	ChatAlbumCache.groups[group] = ids
	ChatAlbumCache.updated[group] = time.Now()
	ChatAlbumCache.mu.Unlock()
	t.Cleanup(func() {
		ChatAlbumCache.mu.Lock()
		delete(ChatAlbumCache.groups, group)
		delete(ChatAlbumCache.updated, group)
		ChatAlbumCache.mu.Unlock()
	})
}

func TestSaveToPMEphemeralCommand(t *testing.T) {
	bot, client := setupTestEnv(t)
	ctx := pmAlbumContext(bot, "")
	ctx.EffectiveMessage.MessageId = 0
	ctx.EffectiveMessage.EphemeralMessageId = 888
	ctx.EffectiveMessage.ReceiverUser = &bot.User

	if err := SaveToPM(bot, ctx); err != nil {
		t.Fatal(err)
	}
	copies := client.callsFor("copyMessage")
	if len(copies) != 1 || copies[0].Params["chat_id"] != int64(42) || copies[0].Params["message_id"] != int64(61) {
		t.Fatalf("copyMessage calls = %v, want one copy of message 61 to user 42", copies)
	}
	if texts := client.sentTexts(); !slices.Equal(texts, []string{"https://t.me/c/123/61"}) {
		t.Errorf("sent texts = %v, want original message link", texts)
	}
	if len(client.callsFor("deleteEphemeralMessage")) != 0 || len(client.callsFor("deleteMessage")) != 0 {
		t.Error("SaveToPM explicitly deleted the ephemeral command")
	}
}

func TestSaveToPMPrivateChatUnavailable(t *testing.T) {
	for _, album := range []bool{false, true} {
		for _, ephemeral := range []bool{false, true} {
			for _, apiErr := range []*gotgbot.TelegramError{
				{Code: 403, Description: "Forbidden: bot can't initiate conversation with a user"},
				{Code: 403, Description: "Forbidden: bot was blocked by the user"},
				{Code: 400, Description: "Bad Request: chat not found"},
			} {
				t.Run(fmt.Sprintf("album=%t/ephemeral=%t/%s", album, ephemeral, apiErr.Description), func(t *testing.T) {
					bot, client := setupTestEnv(t)
					ctx := pmAlbumContext(bot, "")
					method := "copyMessage"
					if album {
						seedPMAlbum(t, "pm-unavailable", []int64{61, 62})
						ctx.EffectiveMessage.ReplyToMessage.MediaGroupId = "pm-unavailable"
						method = "copyMessages"
					}
					if ephemeral {
						ctx.EffectiveMessage.MessageId = 0
						ctx.EffectiveMessage.EphemeralMessageId = 888
						ctx.EffectiveMessage.ReceiverUser = &bot.User
					}
					client.setError(method, fmt.Errorf("copy failed: %w", apiErr))
					if err := SaveToPM(bot, ctx); err != nil {
						t.Fatal(err)
					}
					calls := client.callsFor("sendMessage")
					if len(calls) != 1 || calls[0].Params["chat_id"] != ctx.EffectiveChat.Id {
						t.Fatalf("expected one notice in the originating chat, got %v", calls)
					}
					eph, _ := calls[0].Params["ephemeral_message_parameters"].(*gotgbot.EphemeralMessageParameters)
					if eph == nil || eph.ReceiverUserId != 42 {
						t.Fatalf("notice is not restricted to the requesting user: %v", eph)
					}
					text := calls[0].Params["text"].(string)
					for _, want := range []string{"Котик, запусти", `href="https://t.me/testbot"`, "/start", "разблокируй", "повтори команду"} {
						if !strings.Contains(text, want) {
							t.Errorf("notice %q is missing %q", text, want)
						}
					}
					if len(client.callsFor("deleteMessage")) != 0 || len(client.callsFor("deleteEphemeralMessage")) != 0 {
						t.Fatal("failed save removed the command")
					}
				})
			}
		}
	}
}

func TestSaveToPMOtherCopyErrors(t *testing.T) {
	for _, album := range []bool{false, true} {
		for _, copyErr := range []error{
			errors.New("network unavailable"),
			&gotgbot.TelegramError{Code: 429, Description: "Too Many Requests: retry later"},
			&gotgbot.TelegramError{Code: 400, Description: "Bad Request: message to copy not found"},
			&gotgbot.TelegramError{Code: 403, Description: "Forbidden: not enough rights"},
		} {
			t.Run(fmt.Sprintf("album=%t/%s", album, copyErr), func(t *testing.T) {
				bot, client := setupTestEnv(t)
				ctx := pmAlbumContext(bot, "")
				method := "copyMessage"
				if album {
					seedPMAlbum(t, "pm-other-error", []int64{61, 62})
					ctx.EffectiveMessage.ReplyToMessage.MediaGroupId = "pm-other-error"
					method = "copyMessages"
				}
				client.setError(method, copyErr)
				if err := SaveToPM(bot, ctx); !errors.Is(err, copyErr) {
					t.Fatalf("got error %v, want original copy error %v", err, copyErr)
				}
				if len(client.callsFor("sendMessage")) != 0 || len(client.callsFor("deleteMessage")) != 0 {
					t.Fatal("unrelated failure sent a start notice or removed the command")
				}
			})
		}
	}
}

func TestSaveToPMNoticeDeliveryFailure(t *testing.T) {
	bot, client := setupTestEnv(t)
	client.setError("copyMessage", &gotgbot.TelegramError{Code: 403, Description: "Forbidden: bot can't initiate conversation with a user"})
	noticeErr := errors.New("cannot send notice")
	client.setError("sendMessage", noticeErr)
	if err := SaveToPM(bot, pmAlbumContext(bot, "")); !errors.Is(err, noticeErr) {
		t.Fatalf("got %v, want notice delivery error", err)
	}
	if len(client.callsFor("sendMessage")) != 1 || len(client.callsFor("deleteMessage")) != 0 {
		t.Fatal("failed notice was retried publicly or removed the command")
	}
}

// A save must sort a snapshot without changing the live album, and must not
// hold the cache lock while waiting for the Telegram request to finish.
func TestSaveToPMAlbumSnapshot(t *testing.T) {
	bot, client := setupTestEnv(t)
	const group = "pm-snapshot"
	ids := make([]int64, 3, 10)
	copy(ids, []int64{63, 61, 62})
	seedPMAlbum(t, group, ids)
	client.setResult("copyMessages", json.RawMessage(`[{"message_id":999}]`))
	update := pmAlbumContext(bot, group)
	update.EffectiveMessage.MessageId, update.EffectiveMessage.MediaGroupId = 64, group
	var writer sync.WaitGroup
	client.Observe = func(method string, params map[string]any) {
		if method != "copyMessages" {
			return
		}
		done := make(chan struct{})
		writer.Go(func() {
			CacheAlbumId(bot, update)
			close(done)
		})
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("Telegram request blocks incoming album messages")
		}
	}
	if err := SaveToPM(bot, pmAlbumContext(bot, group)); err != nil {
		t.Fatal(err)
	}
	writer.Wait()
	calls := client.callsFor("copyMessages")
	if len(calls) != 1 || !reflect.DeepEqual(calls[0].Params["message_ids"], []int64{61, 62, 63}) {
		t.Fatalf("copied ids = %v, want the sorted original snapshot", calls)
	}
	ChatAlbumCache.mu.Lock()
	after := slices.Clone(ChatAlbumCache.groups[group])
	ChatAlbumCache.mu.Unlock()
	if !reflect.DeepEqual(after, []int64{63, 61, 62, 64}) {
		t.Fatalf("saving mutated the live album: %v", after)
	}
	if len(client.callsFor("deleteMessage")) != 1 {
		t.Error("successful save did not remove the command")
	}
}

func TestSaveToPMUncachedAlbum(t *testing.T) {
	for _, tc := range []struct {
		name string
		ids  []int64
	}{
		{"missing", nil},
		{"empty", []int64{}},
		{"partial", []int64{62}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bot, client := setupTestEnv(t)
			group := "pm-uncached-" + tc.name
			if tc.ids != nil {
				seedPMAlbum(t, group, tc.ids)
			}
			if err := SaveToPM(bot, pmAlbumContext(bot, group)); err != nil {
				t.Fatal(err)
			}
			calls := client.callsFor("copyMessage")
			if len(calls) != 1 || calls[0].Params["chat_id"] != int64(42) || calls[0].Params["message_id"] != int64(61) || len(client.callsFor("copyMessages")) != 0 {
				t.Fatalf("uncached album did not fall back to its replied-to message: %v", calls)
			}
		})
	}
}

func TestSaveToPMAfterAlbumExpiry(t *testing.T) {
	bot, client := setupTestEnv(t)
	const group = "pm-expiry"
	seedPMAlbum(t, group, nil)
	old := time.Now().Add(-albumCacheTTL - time.Minute)
	ChatAlbumCache.add(group, 61, old)
	ChatAlbumCache.add(group, 62, old)
	ChatAlbumCache.add(group, 62, time.Now())
	if err := SaveToPM(bot, pmAlbumContext(bot, group)); err != nil {
		t.Fatal(err)
	}
	calls := client.callsFor("copyMessage")
	if len(calls) != 1 || calls[0].Params["message_id"] != int64(61) || len(client.callsFor("copyMessages")) != 0 {
		t.Fatalf("redelivered sibling replaced the selected message: %+v", calls)
	}
}

func TestSaveToPMAlbumCopyFailure(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"nothing copied", nil},
		{"Telegram rejected copy", errors.New("copy failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bot, client := setupTestEnv(t)
			seedPMAlbum(t, "pm-copy-failure", []int64{61, 62})
			if tc.err != nil {
				client.setError("copyMessages", tc.err)
			}
			if err := SaveToPM(bot, pmAlbumContext(bot, "pm-copy-failure")); err == nil {
				t.Fatal("failed or empty copy must return an error instead of indexing an empty response")
			}
			if len(client.callsFor("sendMessage")) != 0 || len(client.callsFor("deleteMessage")) != 0 {
				t.Fatal("failed save sent a success link or removed the command")
			}
		})
	}
}

func TestSaveToPMConcurrentAlbumUpdates(t *testing.T) {
	bot, client := setupTestEnv(t)
	const group = "pm-concurrent"
	seedPMAlbum(t, group, append(make([]int64, 0, 10), 63, 61, 62))
	client.setResult("copyMessages", json.RawMessage(`[{"message_id":999}]`))
	// Separate keys exercise concurrent map writes; the shared album also gains
	// its remaining messages while multiple users request sorted snapshots.
	for i := range 64 {
		seedPMAlbum(t, fmt.Sprintf("pm-background-%d", i), nil)
	}
	start := make(chan struct{})
	errs := make(chan error, 128)
	var wg sync.WaitGroup
	wg.Go(func() {
		<-start
		for i := range 64 {
			ctx := pmAlbumContext(bot, fmt.Sprintf("pm-background-%d", i))
			ctx.EffectiveMessage.MediaGroupId = ctx.EffectiveMessage.ReplyToMessage.MediaGroupId
			CacheAlbumId(bot, ctx)
			if i < 7 {
				ctx = pmAlbumContext(bot, group)
				ctx.EffectiveMessage.MediaGroupId = group
				ctx.EffectiveMessage.MessageId = int64(70 - i)
				CacheAlbumId(bot, ctx)
			}
			runtime.Gosched()
		}
	})
	for range 32 {
		wg.Go(func() {
			<-start
			for range 4 {
				if err := SaveToPM(bot, pmAlbumContext(bot, group)); err != nil {
					errs <- err
				}
			}
		})
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	calls := client.callsFor("copyMessages")
	if len(calls) != 128 {
		t.Fatalf("copied %d albums, want 128", len(calls))
	}
	for _, call := range calls {
		ids := call.Params["message_ids"].([]int64)
		if !slices.IsSorted(ids) || len(ids) < 3 || len(ids) > 10 || call.Params["chat_id"] != int64(42) {
			t.Fatalf("invalid album snapshot: %v", call.Params)
		}
	}
}
