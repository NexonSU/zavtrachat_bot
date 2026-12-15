package main

import (
	"fmt"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

// Unban user on /unban
func Unban(bot *gotgbot.Bot, context *ext.Context) error {
	if !IsAdminOrModer(context.Message.From.Id) {
		return Denied(bot, context)
	}
	if context.Message.ReplyToMessage == nil && len(context.Args()) < 2 {
		return Reply("Пример использования: <code>/unban {ID или никнейм}</code>\nИли отправь в ответ на какое-либо сообщение <code>/unban</code>", *context)
	}
	target, err := FindCommandTarget(context.Message)
	if err != nil {
		return err
	}
	if Bot.Id == target.Id {
		_, err = bot.SendAnimation(context.Message.Chat.Id, gotgbot.InputFileByID("CgACAgQAAx0CQvXPNQABH62yYQHUkpaPOe79NW4ZnwYZWCNJXW8AAgoBAAK-qkVQnRXXGK03dEMgBA"), &gotgbot.SendAnimationOpts{ParseMode: gotgbot.ParseModeHTML, ReplyParameters: &gotgbot.ReplyParameters{MessageId: context.Message.MessageId, AllowSendingWithoutReply: true}})
		return err
	}
	if err := unbanIfBanned(bot, context.Message.Chat.Id, target.Id); err != nil {
		return err
	}
	return announceRestrictionRemoval(bot, context.Message, fmt.Sprintf("%s разбанен.", MentionUser(&target)))
}

// Without only_if_banned Telegram also removes current members from the group.
func unbanIfBanned(bot *gotgbot.Bot, chatID, userID int64) error {
	ok, err := bot.UnbanChatMember(chatID, userID, &gotgbot.UnbanChatMemberOpts{OnlyIfBanned: true})
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("Telegram отклонил снятие бана")
	}
	return nil
}
