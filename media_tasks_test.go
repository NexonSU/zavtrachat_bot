package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

func TestMediaChatActionRepeatsUntilCancelled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := &fakeBotClient{}
		client.setResult("sendChatAction", []byte("true"))
		bot := &gotgbot.Bot{BotClient: client}
		stop := startMediaChatAction(bot, -100, gotgbot.ChatActionRecordVideo)
		defer stop()

		synctest.Wait()
		if got := len(client.callsFor("sendChatAction")); got != 1 {
			t.Fatalf("initial chat actions = %d, want 1", got)
		}
		time.Sleep(5 * time.Second)
		synctest.Wait()
		if got := len(client.callsFor("sendChatAction")); got != 2 {
			t.Fatalf("chat actions after one tick = %d, want 2", got)
		}

		stop()
		stop()
		time.Sleep(5 * time.Second)
		synctest.Wait()
		if got := len(client.callsFor("sendChatAction")); got != 2 {
			t.Fatalf("chat actions after cancellation = %d, want 2", got)
		}
	})
}

type blockingChatActionClient struct {
	*fakeBotClient
	mu        sync.Mutex
	actions   []string
	abandoned int
	cancelled int
	inflight  sync.WaitGroup
	started   chan struct{}
	startOnce sync.Once
}

func (c *blockingChatActionClient) RequestWithContext(ctx context.Context, token string, method string, params map[string]any, opts *gotgbot.RequestOpts) (json.RawMessage, error) {
	if method != "sendChatAction" {
		return c.fakeBotClient.RequestWithContext(ctx, token, method, params, opts)
	}
	c.inflight.Add(1)
	defer c.inflight.Done()
	c.mu.Lock()
	c.actions = append(c.actions, fmt.Sprint(params["action"]))
	c.mu.Unlock()
	c.startOnce.Do(func() { close(c.started) })
	select {
	case <-ctx.Done():
		c.mu.Lock()
		c.cancelled++
		c.mu.Unlock()
		return nil, ctx.Err()
	case <-time.After(3 * time.Second):
		c.mu.Lock()
		c.abandoned++
		c.mu.Unlock()
		return json.RawMessage("true"), nil
	}
}

func TestMediaCommandsCancelInFlightChatAction(t *testing.T) {
	for _, c := range []struct {
		name    string
		handler func(*gotgbot.Bot, *ext.Context) error
		command string
		media   string
		reply   *gotgbot.Message
		action  string
	}{
		{"convert", Convert, "/convert gif", "video", &gotgbot.Message{Video: &gotgbot.Video{FileId: "convert"}}, gotgbot.ChatActionUploadDocument},
		{"invert", Invert, "/invert", "video", &gotgbot.Message{Video: &gotgbot.Video{FileId: "invert"}}, gotgbot.ChatActionUploadDocument},
		{"loop", Loop, "/loop", "video_only", &gotgbot.Message{Animation: &gotgbot.Animation{FileId: "loop"}}, gotgbot.ChatActionRecordVideo},
		{"distort", Distort, "/distort", "video_only", &gotgbot.Message{Video: &gotgbot.Video{FileId: "distort"}}, gotgbot.ChatActionUploadDocument},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.name == "distort" {
				requireMediaTool(t, "convert")
			}
			bot, client := setupDistortScenario(t)
			fakeMediaFile(t, client, ffmpegMedia(t, c.media))
			blocking := &blockingChatActionClient{fakeBotClient: client, started: make(chan struct{})}
			bot.BotClient = blocking
			if err := c.handler(bot, testReplyContext(bot, c.command, testUser(42), c.reply)); err != nil {
				t.Fatal(err)
			}
			select {
			case <-blocking.started:
			case <-time.After(time.Second):
				t.Fatal("the command never sent a chat action")
			}
			finished := make(chan struct{})
			go func() {
				blocking.inflight.Wait()
				close(finished)
			}()
			select {
			case <-finished:
			case <-time.After(time.Second):
				t.Fatal("chat action request outlived the command")
			}
			blocking.mu.Lock()
			defer blocking.mu.Unlock()
			if blocking.abandoned != 0 {
				t.Fatalf("%d chat action requests were never cancelled", blocking.abandoned)
			}
			if len(blocking.actions) == 0 || blocking.cancelled != len(blocking.actions) {
				t.Fatalf("chat actions = %d, cancelled = %d, want every started action cancelled", len(blocking.actions), blocking.cancelled)
			}
			for _, action := range blocking.actions {
				if action != c.action {
					t.Fatalf("chat action = %q, want %q", action, c.action)
				}
			}
		})
	}
}

func TestMediaQueueBoundsAndRecovery(t *testing.T) {
	q := newMediaTaskQueue(2, 1, time.Second, time.Minute)
	_, first, err := q.acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	_, second, err := q.acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer first()
	defer second()
	waiting, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		_, release, err := q.acquire(waiting)
		if release != nil {
			release()
		}
		result <- err
	}()
	deadline := time.Now().Add(time.Second)
	for len(q.admitted) != 3 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if len(q.admitted) != 3 {
		t.Fatal("waiting job did not enter queue")
	}
	if _, _, err := q.acquire(context.Background()); err == nil {
		t.Fatal("full queue accepted another job")
	}
	// Ordinary commands must remain independent of the heavy-job queue.
	bot, _ := setupTestEnv(t)
	if err := Ping(bot, testContext(bot, "/ping", testUser(42))); err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatalf("waiting cancellation lost: %v", err)
	}
	first()
	first() // Repeated cleanup must not release another running job's slot.
	ctx, release, err := q.acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	release()
	if ctx.Err() != context.Canceled || len(q.admitted) != 1 {
		t.Fatal("release did not cancel the job or leaked a slot")
	}
}

func TestMediaQueueConcurrentAndTimeouts(t *testing.T) {
	q := newMediaTaskQueue(2, 30, time.Second, time.Minute)
	var active, peak atomic.Int64
	var wg sync.WaitGroup
	for range 24 {
		wg.Go(func() {
			_, release, err := q.acquire(context.Background())
			if err != nil {
				t.Error(err)
				return
			}
			n := active.Add(1)
			for old := peak.Load(); n > old && !peak.CompareAndSwap(old, n); old = peak.Load() {
			}
			time.Sleep(time.Millisecond)
			active.Add(-1)
			release()
		})
	}
	wg.Wait()
	if peak.Load() != 2 || len(q.admitted) != 0 {
		t.Fatalf("parallel limit or cleanup failed: peak=%d queued=%d", peak.Load(), len(q.admitted))
	}
	q = newMediaTaskQueue(1, 1, 10*time.Millisecond, 40*time.Millisecond)
	ctx, release, err := q.acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, _, err := q.acquire(context.Background()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("waiting timeout lost: %v", err)
	}
	select {
	case <-ctx.Done():
		if ctx.Err() != context.DeadlineExceeded {
			t.Fatal(ctx.Err())
		}
	case <-time.After(time.Second):
		t.Fatal("job has no deadline")
	}
}
