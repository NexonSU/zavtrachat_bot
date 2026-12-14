package main

import (
	"fmt"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

// Mute user on /mute
func Mute(bot *gotgbot.Bot, context *ext.Context) error {
	if !IsAdminOrModer(context.Message.From.Id) {
		return Denied(bot, context)
	}
	if context.Message.ReplyToMessage == nil && len(context.Args()) < 2 {
		return Reply("Пример использования: <code>/mute {ID или никнейм}</code>\nИли отправь в ответ на какое-либо сообщение <code>/mute</code>\nЕсли нужно замьютить на время, то добавь время в секундах через пробел.", *context)
	}
	target, duration, err := restrictionTarget(context.Message)
	if err != nil {
		return err
	}
	until := time.Now().Unix() + duration
	trueVal := true
	ok, err := restrictChatMemberTracked(bot, context.Message.Chat.Id, target.Id, gotgbot.ChatPermissions{
		CanSendMessages:    false,
		CanReactToMessages: &trueVal,
	}, &gotgbot.RestrictChatMemberOpts{UntilDate: until}, context.Message.From, "mute")
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("Telegram отклонил мут")
	}
	if err := statsAdd(7, GetStartOfDay(), target.Id, duration); err != nil {
		return err
	}
	return Reply(fmt.Sprintf("Пользователь %s больше не может отправлять сообщения%s (%s).", MentionUser(&target), RestrictionTimeMessage(until), formatDuration(duration)), *context)
}
