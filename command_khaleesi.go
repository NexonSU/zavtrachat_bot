package main

import (
	"strings"
	"unicode/utf16"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

// Keep usernames readable without pinging them, including on repeated input.
func khaleesiPlainMentions(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "@\u200b", "@"), "@", "@\u200b")
}

// Khaleesi replies to the original message and credits the requester.
func Khaleesi(bot *gotgbot.Bot, context *ext.Context) error {
	if context.Message.ReplyToMessage == nil {
		return Reply("Пример использования:\n/khaleesi в ответ на сообщение.", *context)
	}
	if isCurrentBotMessage(bot, context.Message.ReplyToMessage) {
		return sendSelfReplyNotice(bot, context)
	}
	source := context.Message.ReplyToMessage
	text := source.Text
	if text == "" {
		text = source.Caption
	}
	if text == "" {
		return Reply("Текст не найден в указанном сообщении.", *context)
	}

	requester := UserFullName(context.EffectiveUser)
	if context.EffectiveUser.Username != "" {
		requester = "@" + context.EffectiveUser.Username
	}
	// Keep the user's text literal. Telegram entity offsets count UTF-16
	// units in the final text, including the invisible mention separators.
	body := khaleesiPlainMentions(khaleesiText(text)) + "\n\n"
	credit := khaleesiPlainMentions("По просьбе " + requester)
	_, err := bot.SendMessage(context.EffectiveChat.Id, body+credit, &gotgbot.SendMessageOpts{
		Entities: []gotgbot.MessageEntity{{
			Type:   "italic",
			Offset: int64(len(utf16.Encode([]rune(body)))),
			Length: int64(len(utf16.Encode([]rune(credit)))),
		}},
		ReplyParameters: &gotgbot.ReplyParameters{
			MessageId:                source.MessageId,
			AllowSendingWithoutReply: true,
		},
	})
	if err != nil {
		return err
	}
	return Remove(bot, context)
}
