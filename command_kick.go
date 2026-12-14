package main

import (
	"fmt"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

// Kick user on /kick
func Kick(bot *gotgbot.Bot, context *ext.Context) error {
	if !IsAdminOrModer(context.Message.From.Id) {
		return Denied(bot, context)
	}
	if context.Message.ReplyToMessage == nil && len(context.Args()) < 2 {
		return Reply("Пример использования: <code>/kick {ID или никнейм}</code>\nИли отправь в ответ на какое-либо сообщение <code>/kick</code>", *context)
	}
	target, err := FindCommandTarget(context.Message)
	if err != nil {
		return err
	}
	// Allow immediate re-entry. If the second request fails, the ban still
	// expires on its own in a supergroup.
	until := time.Now().Add(time.Minute).Unix()
	ok, err := bot.BanChatMember(context.Message.Chat.Id, target.Id, &gotgbot.BanChatMemberOpts{UntilDate: until})
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("Telegram отклонил исключение участника")
	}
	if err := unbanIfBanned(bot, context.Message.Chat.Id, target.Id); err != nil {
		return fmt.Errorf("участник исключён, но снять бан сразу не удалось: %w", err)
	}
	return Reply(fmt.Sprintf("Пользователь %s исключен.", MentionUser(&target)), *context)
}
