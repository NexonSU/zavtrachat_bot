package main

import (
	"fmt"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

// Ban user on /ban
func Ban(bot *gotgbot.Bot, context *ext.Context) error {
	if !IsAdminOrModer(context.Message.From.Id) {
		return Denied(bot, context)
	}
	if context.Message.ReplyToMessage == nil && len(context.Args()) < 2 {
		return Reply("Пример использования: <code>/ban {ID или никнейм}</code>\nИли отправь в ответ на какое-либо сообщение <code>/ban</code>\nЕсли нужно забанить на время, то добавь время в секундах через пробел.", *context)
	}
	target, duration, err := restrictionTarget(context.Message)
	if err != nil {
		return err
	}
	until := time.Now().Unix() + duration
	ok, err := bot.BanChatMember(context.Message.Chat.Id, target.Id, &gotgbot.BanChatMemberOpts{UntilDate: until})
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("Telegram отклонил бан")
	}
	return Reply(fmt.Sprintf("Пользователь %s забанен%s (%s).", MentionUser(&target), RestrictionTimeMessage(until), formatDuration(duration)), *context)
}
