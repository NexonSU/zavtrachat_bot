package main

import (
	"errors"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

type channelAlbum struct {
	ids        []int64
	stream     bool
	generation uint64
	timer      *time.Timer
}

type channelAlbumCache struct {
	mu     sync.Mutex
	albums map[string]*channelAlbum
}

var cache = &channelAlbumCache{albums: make(map[string]*channelAlbum)}

// Forward channel post to chat
func ForwardChannelPost(bot *gotgbot.Bot, context *ext.Context) error {
	if context.EffectiveMessage == nil || context.EffectiveChat.Id != Config.Channel {
		return nil
	}

	if context.EffectiveMessage.MediaGroupId == "" {
		return forwardMessages(context.EffectiveChat.Id, Config.Chat, []int64{context.EffectiveMessage.MessageId}, streamPost(context.EffectiveMessage))
	}

	cache.mu.Lock()
	defer cache.mu.Unlock()
	cache.queue(context.EffectiveChat.Id, context.EffectiveMessage)
	return nil
}

func (c *channelAlbumCache) queue(from int64, msg *gotgbot.Message) {
	groupID := msg.MediaGroupId
	album := c.albums[groupID]
	if album == nil {
		album = &channelAlbum{}
		c.albums[groupID] = album
	}
	if !slices.Contains(album.ids, msg.MessageId) {
		album.ids = append(album.ids, msg.MessageId)
	}
	album.stream = album.stream || streamPost(msg)
	if album.timer != nil {
		album.timer.Stop()
	}
	album.generation++
	generation := album.generation
	album.timer = time.AfterFunc(500*time.Millisecond, func() {
		c.mu.Lock()
		if c.albums[groupID] != album || album.generation != generation {
			c.mu.Unlock()
			return
		}
		delete(c.albums, groupID)
		c.mu.Unlock()
		if err := forwardMessages(from, Config.Chat, album.ids, album.stream); err != nil {
			log.Printf("Failed to forward album %s: %v", groupID, err)
		}
	})
}

func streamPost(msg *gotgbot.Message) bool {
	if strings.Contains(msg.GetText(), "zavtracast/live") {
		return true
	}
	for _, entity := range slices.Concat(msg.CaptionEntities, msg.Entities) {
		if (entity.Type == "url" || entity.Type == "text_link") && strings.Contains(entity.Url, "zavtracast/live") {
			return true
		}
	}
	return false
}

func forwardMessages(from int64, to int64, messageIds []int64, stream bool) error {
	streamChannel := Config.StreamChannel
	slices.Sort(messageIds)
	_, err := Bot.ForwardMessages(to, from, messageIds, nil)
	if streamChannel != 0 && stream {
		_, streamErr := Bot.ForwardMessages(streamChannel, from, messageIds, nil)
		return errors.Join(err, streamErr)
	}
	return err
}
