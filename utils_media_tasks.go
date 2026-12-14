package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/NexonSU/go-ytdlp"
	"github.com/PaulSonOfLars/gotgbot/v2"
	ffmpeg "github.com/u2takey/ffmpeg-go"
	"golang.org/x/sync/semaphore"
)

// Bound expensive jobs independently of the dispatcher: ordinary commands
// keep working while two media jobs run and at most eight wait for a slot.
var mediaTasks = newMediaTaskQueue(2, 8, 30*time.Second, 5*time.Minute)

// Cancel at the phase change or on return, even if the next update is still waiting.
func startMediaChatAction(bot *gotgbot.Bot, chatID int64, action string) context.CancelFunc {
	ctx, stop := context.WithCancel(context.Background())
	go func() {
		for ctx.Err() == nil {
			bot.SendChatActionWithContext(ctx, chatID, action, nil)
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
		}
	}()
	return stop
}

type mediaTaskQueue struct {
	mu                      sync.Mutex
	active, waiting         int
	workers, waitingLimit   int
	slots                   *semaphore.Weighted
	admitted                chan struct{}
	waitTimeout, jobTimeout time.Duration
}

func newMediaTaskQueue(workers, waiting int, waitTimeout, jobTimeout time.Duration) *mediaTaskQueue {
	return &mediaTaskQueue{
		workers: workers, waitingLimit: waiting, slots: semaphore.NewWeighted(int64(workers)), admitted: make(chan struct{}, workers+waiting),
		waitTimeout: waitTimeout, jobTimeout: jobTimeout,
	}
}

func (q *mediaTaskQueue) acquire(parent context.Context) (context.Context, func(), error) {
	if err := parent.Err(); err != nil {
		return nil, nil, err
	}
	select {
	case q.admitted <- struct{}{}:
	default:
		return nil, nil, fmt.Errorf("очередь обработки файлов заполнена, попробуй позже")
	}
	q.mu.Lock()
	q.waiting++
	q.mu.Unlock()
	waitCtx, cancelWait := context.WithTimeout(parent, q.waitTimeout)
	err := q.slots.Acquire(waitCtx, 1)
	cancelWait()
	q.mu.Lock()
	q.waiting--
	if err == nil {
		q.active++
	}
	q.mu.Unlock()
	if err != nil {
		<-q.admitted
		return nil, nil, fmt.Errorf("не удалось дождаться обработки файла: %w", err)
	}
	ctx, cancel := context.WithTimeout(parent, q.jobTimeout)
	var once sync.Once
	release := func() {
		once.Do(func() {
			cancel()
			q.mu.Lock()
			q.active--
			q.mu.Unlock()
			q.slots.Release(1)
			<-q.admitted
		})
	}
	return ctx, release, nil
}

func (q *mediaTaskQueue) snapshot() (active, waiting, workers, waitingLimit int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.active, q.waiting, q.workers, q.waitingLimit
}

func runMediaCommand(ctx context.Context, cmd *exec.Cmd) error {
	configureMediaProcess(cmd)
	cmd.WaitDelay = 2 * time.Second
	err := cmd.Run()
	if ctx.Err() != nil {
		return fmt.Errorf("превышено время обработки файла: %w", ctx.Err())
	}
	return err
}

func runMediaFFmpeg(ctx context.Context, stream *ffmpeg.Stream) error {
	cmd := exec.CommandContext(ctx, stream.FfmpegPath, stream.GetArgs()...)
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = os.Stdout, &stderr
	err := runMediaCommand(ctx, cmd)
	if stderr.Len() > 0 {
		_, _ = os.Stderr.WriteString(redactToken(stderr.String()))
	}
	return err
}

// Use the builder's arguments but own the process lifecycle: cancelling the
// downloader must also terminate child FFmpeg processes, not just yt-dlp.
func runMediaDownload(ctx context.Context, builder *ytdlp.Command, link string) ([]*ytdlp.ExtractedInfo, error) {
	if Config != nil && Config.Proxy != "" {
		builder.Proxy(Config.Proxy)
	}
	if err := builder.GetFlagConfig().Validate(); err != nil {
		return nil, err
	}
	cmd := builder.BuildCommand(ctx, link)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := runMediaCommand(ctx, cmd); err != nil {
		return nil, fmt.Errorf("yt-dlp: %w", err)
	}
	var infos []*ytdlp.ExtractedInfo
	for line := range bytes.SplitSeq(stdout.Bytes(), []byte{'\n'}) {
		if !json.Valid(line) {
			continue
		}
		raw := json.RawMessage(line)
		info, err := ytdlp.ParseExtractedInfo(&raw)
		if err != nil {
			return nil, err
		}
		if info.Type != "" {
			infos = append(infos, info)
		}
	}
	return infos, nil
}
