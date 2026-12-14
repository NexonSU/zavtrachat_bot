package main

import (
	"errors"
	"fmt"
	"html"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

// Resend post on user request
func SaveToPM(bot *gotgbot.Bot, context *ext.Context) error {
	if context.EffectiveMessage == nil || context.EffectiveMessage.ReplyToMessage == nil {
		return Reply("Пример использования:\n/topm в ответ на какое-либо сообщение\nБот должен быть запущен и разблокирован в личке.", *context)
	}
	link := fmt.Sprintf("https://t.me/c/%v/%v", strings.TrimLeft(strings.TrimLeft(strconv.Itoa(int(context.EffectiveChat.Id)), "-1"), "0"), context.EffectiveMessage.ReplyToMessage.MessageId)
	var err error
	var msg *gotgbot.MessageId
	var msgIds []int64
	if groupID := context.EffectiveMessage.ReplyToMessage.MediaGroupId; groupID != "" {
		msgIds = ChatAlbumCache.get(groupID, time.Now())
	}
	// A partial or repopulated cache can contain only neighbouring items.
	// Always include the message the user actually selected.
	if slices.Contains(msgIds, context.EffectiveMessage.ReplyToMessage.MessageId) {
		// Sort only this request's snapshot. Incoming album messages and other
		// saves can keep using the cache while Telegram copies the messages.
		slices.Sort(msgIds)
		msgs, err := Bot.CopyMessages(context.EffectiveSender.User.Id, context.EffectiveChat.Id, msgIds, nil)
		if err != nil {
			return saveToPMCopyError(bot, context, err)
		}
		if len(msgs) == 0 {
			return fmt.Errorf("не удалось сохранить альбом: Telegram не скопировал ни одного сообщения")
		}
		msg = &msgs[0]
	} else {
		msg, err = Bot.CopyMessage(context.EffectiveSender.User.Id, context.EffectiveChat.Id, context.EffectiveMessage.ReplyToMessage.MessageId, nil)
		if err != nil {
			return saveToPMCopyError(bot, context, err)
		}
	}
	if _, err := Bot.SendMessage(context.EffectiveSender.User.Id, link, &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeHTML, ReplyParameters: &gotgbot.ReplyParameters{MessageId: msg.MessageId, AllowSendingWithoutReply: true}}); err != nil {
		// The copy is already in the PM; only the link is missing, so the
		// command keeps its successful answer.
		log.Printf("topm: the copy reached %v, the link did not: %v", context.EffectiveSender.User.Id, err)
	}
	// Leave the hidden command to expire in Telegram after the copy is delivered.
	if context.EffectiveMessage.EphemeralMessageId != 0 {
		return nil
	}
	return Remove(bot, context)
}

// Explain unavailable private chats in the originating chat, where the user can
// still receive a recipient-specific reply without having started the bot.
func saveToPMCopyError(bot *gotgbot.Bot, ctx *ext.Context, err error) error {
	var apiErr *gotgbot.TelegramError
	if !errors.As(err, &apiErr) {
		return err
	}
	description := strings.ToLower(apiErr.Description)
	unavailable := apiErr.Code == 403 && (strings.Contains(description, "bot can't initiate conversation with a user") || strings.Contains(description, "bot was blocked by the user")) ||
		apiErr.Code == 400 && strings.Contains(description, "chat not found")
	if !unavailable {
		return err
	}
	name := "ЗавтраБота"
	if bot.Username != "" {
		name = `<a href="https://t.me/` + html.EscapeString(bot.Username) + `">ЗавтраБота</a>`
	}
	return sendZBHelp(bot, ctx, "Котик, запусти "+name+" в личке и нажми там /start 🐾\nЕсли бот заблокирован — сначала разблокируй его. Потом повтори команду сохранения.")
}
