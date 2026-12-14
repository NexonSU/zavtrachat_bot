package main

import (
	"strconv"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// Send top 10 pidors of year on /pidorstats
func Pidorstats(bot *gotgbot.Bot, context *ext.Context) error {
	// prt will replace fmt package to format text according plurals defined in utils package
	// If no plural rule matched it will be ignored and processed as usual formatting
	prt := message.NewPrinter(language.Russian)

	var i = 0
	var year = time.Now().Year()
	var username string
	var count int64
	if len(context.Args()) == 2 {
		argYear, err := strconv.Atoi(context.Args()[1])
		if err != nil {
			return err
		}
		if argYear == 2077 {
			_, err := bot.SendVideo(context.Message.Chat.Id, gotgbot.InputFileByID("BAACAgIAAx0CRXO-MQADWWB4LQABzrOqWPkq-JXIi4TIixY4dwACPw4AArBgwUt5sRu-_fDR5x4E"), &gotgbot.SendVideoOpts{ParseMode: gotgbot.ParseModeHTML, ReplyParameters: &gotgbot.ReplyParameters{MessageId: context.Message.MessageId}})
			return err
		}
		if argYear < year && argYear > 2018 {
			year = argYear
		}
	}
	var pidorall strings.Builder
	pidorall.WriteString("Топ-10 пидоров за " + strconv.Itoa(year) + " год:\n\n")
	start := time.Date(year, 1, 1, 0, 0, 0, 0, time.Local)
	result, err := DB.Table("pidor_stats").
		Select("pidor_lists.username, COUNT(*) AS count").
		Joins("JOIN pidor_lists ON pidor_lists.id = pidor_stats.user_id").
		Where("pidor_stats.date >= ? AND pidor_stats.date < ?", start, start.AddDate(1, 0, 0)).
		Group("pidor_stats.user_id, pidor_lists.username").Order("count DESC").Limit(10).Rows()
	if err != nil {
		return err
	}
	defer result.Close()
	for result.Next() {
		err := result.Scan(&username, &count)
		if err != nil {
			return err
		}
		i++
		pidorall.WriteString(prt.Sprintf("%v. %v - %d %v\n", i, username, count, ruPlural(count, "раз", "раза", "раз")))
	}
	DB.Model(PidorList{}).Count(&count)
	pidorall.WriteString(prt.Sprintf("\nВсего участников — %d", count))
	_, err = context.Message.Reply(bot, pidorall.String(), &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeHTML})
	return err
}
