package main

import (
	"fmt"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

// Kick user on /kick
func Kick(bot *gotgbot.Bot, context *ext.Context) error {
	if !IsAdminOrModer(context.Message.From.Id) {
		return Denied(bot, context)
	}
	if (context.Message.ReplyToMessage == nil && len(context.Args()) == 1) || (context.Message.ReplyToMessage != nil && len(context.Args()) != 1) {
		return Reply("Пример использования: <code>/kick {ID или никнейм}</code>\nИли отправь в ответ на какое-либо сообщение <code>/kick</code>", *context)
	}
	target, err := FindCommandTarget(*context.Message, context.Args())
	if err != nil {
		return err
	}
	// Ban then unban: this is how Telegram kicks a member while still letting
	// them rejoin via invite link. (Previously this only unbanned the target.)
	_, err = bot.BanChatMember(context.Message.Chat.Id, target.Id, nil)
	if err != nil {
		return err
	}
	_, err = bot.UnbanChatMember(context.Message.Chat.Id, target.Id, nil)
	if err != nil {
		return err
	}
	return Reply(fmt.Sprintf("Пользователь <a href=\"tg://user?id=%v\">%v</a> исключен.", target.Id, UserFullName(&target)), *context)
}
