package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

// channelPostContext builds an ext.Context for a channel post in Config.Channel.
func channelPostContext(bot *gotgbot.Bot, msg *gotgbot.Message) *ext.Context {
	msg.Chat = gotgbot.Chat{Id: Config.Channel, Type: "channel"}
	return ext.NewContext(bot, &gotgbot.Update{UpdateId: 1, ChannelPost: msg}, nil)
}

func stopChannelAlbums(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		cache.mu.Lock()
		for groupID, album := range cache.albums {
			album.timer.Stop()
			delete(cache.albums, groupID)
		}
		cache.mu.Unlock()
	})
}

func channelAlbumPost(caption string, id int64, group string) *gotgbot.Message {
	msg := testMessage("", nil)
	msg.Caption = caption
	msg.Photo = []gotgbot.PhotoSize{{FileId: fmt.Sprintf("photo-%d", id)}}
	msg.MessageId = id
	msg.MediaGroupId = group
	return msg
}

func channelAlbumLinkPost(id int64, group string) *gotgbot.Message {
	msg := channelAlbumPost("стрим", id, group)
	msg.CaptionEntities = []gotgbot.MessageEntity{{Type: "text_link", Offset: 0, Length: 5, Url: "https://twitch.tv/zavtracast/live"}}
	return msg
}

func TestForwardChannelAlbumRouting(t *testing.T) {
	for _, tc := range []struct {
		name   string
		posts  []*gotgbot.Message
		ids    []int64
		stream bool
	}{
		{
			name:   "live caption on the first item only",
			posts:  []*gotgbot.Message{channelAlbumPost("zavtracast/live альбом", 301, "routing-first"), channelAlbumPost("", 302, "routing-first")},
			ids:    []int64{301, 302},
			stream: true,
		},
		{
			name:   "hidden caption link on the first item only",
			posts:  []*gotgbot.Message{channelAlbumLinkPost(351, "routing-link"), channelAlbumPost("", 352, "routing-link")},
			ids:    []int64{351, 352},
			stream: true,
		},
		{
			name:   "redelivered item",
			posts:  []*gotgbot.Message{channelAlbumPost("", 402, "routing-dup"), channelAlbumPost("", 401, "routing-dup"), channelAlbumPost("", 402, "routing-dup")},
			ids:    []int64{401, 402},
			stream: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bot, client := setupTestEnv(t)
			Config.Channel = -400
			Config.StreamChannel = -500
			stopChannelAlbums(t)
			for _, post := range tc.posts {
				if err := ForwardChannelPost(bot, channelPostContext(bot, post)); err != nil {
					t.Fatal(err)
				}
			}
			want := 1
			if tc.stream {
				want = 2
			}
			waitForCalls(t, client, "forwardMessages", want)
			time.Sleep(700 * time.Millisecond)
			calls := client.callsFor("forwardMessages")
			if len(calls) != want {
				t.Fatalf("forwardMessages calls = %d, want %d", len(calls), want)
			}
			for i, call := range calls {
				if ids, ok := call.Params["message_ids"].([]int64); !ok || !reflect.DeepEqual(ids, tc.ids) {
					t.Errorf("call %d message_ids = %v, want %v", i, call.Params["message_ids"], tc.ids)
				}
			}
			if tc.stream && calls[1].Params["chat_id"] != Config.StreamChannel {
				t.Errorf("stream forward chat_id = %v, want %v", calls[1].Params["chat_id"], Config.StreamChannel)
			}
		})
	}
}

func TestForwardChannelAlbumStaleTimer(t *testing.T) {
	bot, client := setupTestEnv(t)
	Config.Channel = -400
	stopChannelAlbums(t)
	if err := ForwardChannelPost(bot, channelPostContext(bot, channelAlbumPost("", 501, "stale-timer"))); err != nil {
		t.Fatal(err)
	}
	cache.mu.Lock()
	time.Sleep(800 * time.Millisecond)
	cache.queue(Config.Channel, channelAlbumPost("", 502, "stale-timer"))
	cache.mu.Unlock()
	time.Sleep(200 * time.Millisecond)
	if n := len(client.callsFor("forwardMessages")); n != 0 {
		t.Fatalf("stale timer forwarded the rescheduled album: %d calls", n)
	}
	waitForCalls(t, client, "forwardMessages", 1)
	time.Sleep(700 * time.Millisecond)
	calls := client.callsFor("forwardMessages")
	if len(calls) != 1 {
		t.Fatalf("forwardMessages calls = %d, want 1", len(calls))
	}
	if ids, ok := calls[0].Params["message_ids"].([]int64); !ok || !reflect.DeepEqual(ids, []int64{501, 502}) {
		t.Fatalf("message_ids = %v, want [501 502]", calls[0].Params["message_ids"])
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if _, ok := cache.albums["stale-timer"]; ok {
		t.Fatal("forwarded album stayed in the cache")
	}
}

// TestForwardChannelPost covers the channel -> chat forwarding, including the
// album batching timer and the extra live-stream channel copy.
func TestForwardChannelPost(t *testing.T) {
	bot, client := setupTestEnv(t)
	// Set both channel ids up front: writing Config.StreamChannel later would
	// race with the album batching timer goroutine reading it in forwardMessages.
	Config.Channel = -400
	Config.StreamChannel = -500
	// Stop any batching timer before setupTestEnv restores the Bot global,
	// otherwise the timer callback would run against a nil Bot.
	stopChannelAlbums(t)

	// Posts outside the configured channel are ignored.
	other := testMessage("пост", nil)
	if err := ForwardChannelPost(bot, ext.NewContext(bot, &gotgbot.Update{UpdateId: 1, Message: other}, nil)); err != nil {
		t.Fatalf("ForwardChannelPost (other chat): %v", err)
	}
	if n := len(client.callsFor("forwardMessages")); n != 0 {
		t.Errorf("ForwardChannelPost (other chat): forwardMessages calls = %d, want 0", n)
	}

	// A single channel post is forwarded to the main chat immediately.
	client.Calls = nil
	post := testMessage("пост", nil)
	post.MessageId = 100
	if err := ForwardChannelPost(bot, channelPostContext(bot, post)); err != nil {
		t.Fatalf("ForwardChannelPost: %v", err)
	}
	calls := client.callsFor("forwardMessages")
	if len(calls) != 1 {
		t.Fatalf("ForwardChannelPost: forwardMessages calls = %d, want 1", len(calls))
	}
	if calls[0].Params["chat_id"] != int64(Config.Chat) || calls[0].Params["from_chat_id"] != int64(Config.Channel) {
		t.Errorf("ForwardChannelPost: chat_id = %v, from_chat_id = %v, want %v -> %v",
			calls[0].Params["chat_id"], calls[0].Params["from_chat_id"], Config.Chat, Config.Channel)
	}
	if ids, ok := calls[0].Params["message_ids"].([]int64); !ok || !reflect.DeepEqual(ids, []int64{100}) {
		t.Errorf("ForwardChannelPost: message_ids = %v, want [100]", calls[0].Params["message_ids"])
	}

	// An album is batched: the second post resets the timer, and the whole
	// group is forwarded once as sorted message ids. The post is a live one so
	// the timer goroutine makes a second API call after reading Config - waiting
	// for that call through the client mutex gives the race detector a
	// happens-before edge before setupTestEnv restores the Config global.
	client.Calls = nil
	first := testMessage("zavtracast/live альбом 1", nil)
	first.MessageId = 102
	first.MediaGroupId = "test-album-forward"
	second := testMessage("zavtracast/live альбом 2", nil)
	second.MessageId = 101
	second.MediaGroupId = "test-album-forward"
	if err := ForwardChannelPost(bot, channelPostContext(bot, first)); err != nil {
		t.Fatalf("ForwardChannelPost (album 1): %v", err)
	}
	if err := ForwardChannelPost(bot, channelPostContext(bot, second)); err != nil {
		t.Fatalf("ForwardChannelPost (album 2): %v", err)
	}
	if n := len(client.callsFor("forwardMessages")); n != 0 {
		t.Errorf("ForwardChannelPost (album): forwardMessages calls before the timer = %d, want 0", n)
	}
	waitForCalls(t, client, "forwardMessages", 2)
	calls = client.callsFor("forwardMessages")
	if ids, ok := calls[0].Params["message_ids"].([]int64); !ok || !reflect.DeepEqual(ids, []int64{101, 102}) {
		t.Errorf("ForwardChannelPost (album): message_ids = %v, want [101 102] sorted", calls[0].Params["message_ids"])
	}
	if calls[1].Params["chat_id"] != int64(Config.StreamChannel) {
		t.Errorf("ForwardChannelPost (album): stream forward chat_id = %v, want %v", calls[1].Params["chat_id"], Config.StreamChannel)
	}

	// A zavtracast live post is additionally forwarded to the stream channel.
	client.Calls = nil
	live := testMessage("zavtracast/live", nil)
	live.MessageId = 200
	if err := ForwardChannelPost(bot, channelPostContext(bot, live)); err != nil {
		t.Fatalf("ForwardChannelPost (live): %v", err)
	}
	calls = client.callsFor("forwardMessages")
	if len(calls) != 2 {
		t.Fatalf("ForwardChannelPost (live): forwardMessages calls = %d, want 2 (chat + stream channel)", len(calls))
	}
	if calls[1].Params["chat_id"] != int64(Config.StreamChannel) {
		t.Errorf("ForwardChannelPost (live): second forward chat_id = %v, want %v", calls[1].Params["chat_id"], Config.StreamChannel)
	}
}

// TestCacheAlbumId covers the album id caching helper used by SaveToPM.
func TestCacheAlbumId(t *testing.T) {
	bot, _ := setupTestEnv(t)
	t.Cleanup(func() {
		ChatAlbumCache.mu.Lock()
		delete(ChatAlbumCache.groups, "test-album-cache")
		delete(ChatAlbumCache.updated, "test-album-cache")
		ChatAlbumCache.mu.Unlock()
	})

	// Messages without a media group are not cached.
	CacheAlbumId(bot, testContext(bot, "обычное сообщение", testUser(42)))
	ChatAlbumCache.mu.Lock()
	n := len(ChatAlbumCache.groups)
	ChatAlbumCache.mu.Unlock()
	if n != 0 {
		t.Errorf("CacheAlbumId (no album): cached groups = %d, want 0", n)
	}

	// Album messages are appended to their media group.
	msg := testMessage("фото", testUser(42))
	msg.MessageId = 321
	msg.MediaGroupId = "test-album-cache"
	CacheAlbumId(bot, ext.NewContext(bot, &gotgbot.Update{UpdateId: 1, Message: msg}, nil))
	ChatAlbumCache.mu.Lock()
	ids := ChatAlbumCache.groups["test-album-cache"]
	ChatAlbumCache.mu.Unlock()
	if !reflect.DeepEqual(ids, []int64{321}) {
		t.Errorf("CacheAlbumId: cached ids = %v, want [321]", ids)
	}

	CacheAlbumId(bot, ext.NewContext(bot, &gotgbot.Update{UpdateId: 2, Message: msg}, nil))
	ChatAlbumCache.mu.Lock()
	ids = slices.Clone(ChatAlbumCache.groups["test-album-cache"])
	ChatAlbumCache.mu.Unlock()
	if !reflect.DeepEqual(ids, []int64{321}) {
		t.Errorf("CacheAlbumId (redelivered): cached ids = %v, want [321]", ids)
	}
}

func TestAlbumCacheEviction(t *testing.T) {
	c := &AlbumCache{groups: make(map[string][]int64), updated: make(map[string]time.Time)}
	base := time.Unix(1800000000, 0)
	c.add("old", 1, base)
	c.add("recent", 2, base.Add(time.Hour))
	c.add("recent", 3, base.Add(albumCacheTTL))
	c.add("new", 4, base.Add(albumCacheTTL+time.Second))
	want := map[string][]int64{"recent": {2, 3}, "new": {4}}
	if !reflect.DeepEqual(c.groups, want) || len(c.updated) != len(want) {
		t.Fatalf("groups = %v, updated = %v, want %v", c.groups, c.updated, want)
	}

	quiet := base.Add(2*albumCacheTTL + time.Second)
	if got := c.get("new", quiet); !reflect.DeepEqual(got, []int64{4}) {
		t.Errorf("get(new) within the TTL = %v, want [4]", got)
	}
	if got := c.get("recent", quiet); got != nil {
		t.Errorf("get(recent) after the TTL with no new album = %v, want nil", got)
	}
	if _, ok := c.groups["recent"]; ok {
		t.Error("get left the expired album in the cache")
	}

	c.add("new", 5, base.Add(3*albumCacheTTL))
	if got := c.get("new", base.Add(3*albumCacheTTL)); !reflect.DeepEqual(got, []int64{5}) {
		t.Errorf("redelivery after the TTL extended the stale album: %v, want [5]", got)
	}
}

type failingForwardClient struct {
	*fakeBotClient
	chat int64
}

func (c *failingForwardClient) RequestWithContext(ctx context.Context, token string, method string, params map[string]any, opts *gotgbot.RequestOpts) (json.RawMessage, error) {
	if method == "forwardMessages" && fmt.Sprint(params["chat_id"]) == strconv.FormatInt(c.chat, 10) {
		return nil, errors.New("forward to the main chat failed")
	}
	return c.fakeBotClient.RequestWithContext(ctx, token, method, params, opts)
}

func TestForwardMessagesKeepsMainChatError(t *testing.T) {
	bot, client := setupTestEnv(t)
	Config.StreamChannel = -500
	bot.BotClient = &failingForwardClient{fakeBotClient: client, chat: -100}
	if err := forwardMessages(-400, -100, []int64{1, 2}, true); err == nil {
		t.Fatal("a failed main-chat forward was hidden by the successful stream forward")
	}
	if calls := client.callsFor("forwardMessages"); len(calls) != 1 || fmt.Sprint(calls[0].Params["chat_id"]) != "-500" {
		t.Fatalf("stream forward calls = %v, want one call to -500", calls)
	}
}
