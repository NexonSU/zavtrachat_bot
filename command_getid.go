package main

import (
	"fmt"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

// Send userid on /getid
func Getid(bot *gotgbot.Bot, context *ext.Context) error {
	if !IsAdminOrModer(context.Message.From.Id) {
		return Denied(bot, context)
	}
	target := *context.Message.From
	if context.Message.ReplyToMessage != nil || len(context.Args()) > 1 {
		var err error
		target, err = FindCommandTarget(context.Message)
		if err != nil {
			return err
		}
	}
	text := fmt.Sprintf("Firstname: %v\nLastname: %v\nUsername: %v\nUserID: %v", target.FirstName, target.LastName, target.Username, target.Id)
	_, err := bot.SendMessage(context.Message.From.Id, text, nil)
	return err
}
