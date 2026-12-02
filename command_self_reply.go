package main

import (
	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

const selfReplyNotice = "Ты ПОПАл, на Завтработа это не действует"

// Match the actual sender, not a username, bot flag, or forwarded attribution.
func isCurrentBotMessage(bot *gotgbot.Bot, message *gotgbot.Message) bool {
	return bot != nil && bot.Id != 0 && message != nil && message.SenderChat == nil &&
		message.From != nil && message.From.Id == bot.Id
}

func sendSelfReplyNotice(bot *gotgbot.Bot, ctx *ext.Context) error {
	if err := sendZBHelp(bot, ctx, selfReplyNotice); err != nil {
		// Keep delivery failures recipient-specific in the dispatcher too.
		return &quotePrivateError{err}
	}
	return nil
}
