package main

import (
	"fmt"
	"gorm.io/gorm"
	"sync"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

var pidorMu sync.Mutex

var busyPidor = make(map[string]bool)

// Pidor game
func Pidor(bot *gotgbot.Bot, context *ext.Context) error {
	return pidorAt(bot, context, time.Now())
}

func pidorAt(bot *gotgbot.Bot, context *ext.Context, now time.Time) error {
	if context.Message.Chat.Type == "private" {
		return nil
	}
	pidorMu.Lock()
	if busyPidor["pidor"] {
		pidorMu.Unlock()
		return Reply("Команда занята. Попробуйте позже.", *context)
	}
	busyPidor["pidor"] = true
	pidorMu.Unlock()
	defer func() { pidorMu.Lock(); busyPidor["pidor"] = false; pidorMu.Unlock() }()
	var pidor PidorStats
	var pidorToday PidorList
	start, end := dayBounds(now)
	result := DB.Model(PidorStats{}).Where("date >= ? AND date < ?", start, end).First(&pidor)
	if result.Error != nil && result.Error != gorm.ErrRecordNotFound {
		return result.Error
	}
	if result.RowsAffected == 0 {
		if err := DB.Model(PidorList{}).Order("RANDOM()").First(&pidorToday).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return Reply("В игре пока нет участников. Зарегистрируйтесь: /pidoreg", *context)
			}
			return err
		}
		TargetChatMember, err := bot.GetChatMember(context.Message.Chat.Id, pidorToday.Id, nil)
		if err != nil {
			// A Telegram lookup failure does not establish that the user left.
			return Reply("Не удалось проверить участника. Попробуйте запустить розыгрыш ещё раз.", *context)
		}
		winner := TargetChatMember.GetUser()
		if TargetChatMember.GetStatus() == "left" {
			DB.Delete(&pidorToday)
			return Reply(fmt.Sprintf("Я нашел пидора дня, но похоже, что %v вышел из этого чата (вот пидор!), так что попробуйте еще раз, пока я удаляю его из игры!", gameMention(winner)), *context)
		}
		if TargetChatMember.GetStatus() == "kicked" {
			DB.Delete(&pidorToday)
			return Reply(fmt.Sprintf("Я нашел пидора дня, но похоже, что %v был забанен в этом чате (получил пидор!), так что попробуйте еще раз, пока я удаляю его из игры!", gameMention(winner)), *context)
		}
		if err := saveUser(&DB, winner); err != nil {
			return err
		}
		pidor.UserID = pidorToday.Id
		pidor.Date = now
		if err := DB.Create(&pidor).Error; err != nil {
			return err
		}
		messages := [][]string{
			{"Инициирую поиск пидора дня...", "Опять в эти ваши игрульки играете? Ну ладно...", "Woop-woop! That's the sound of da pidor-police!", "Система взломана. Нанесён урон. Запущено планирование контрмер.", "Сейчас поколдуем...", "Инициирую поиск пидора дня...", "Зачем вы меня разбудили...", "Кто сегодня счастливчик?"},
			{"Хм...", "Сканирую...", "Ведётся поиск в базе данных", "Сонно смотрит на бумаги", "(Ворчит) А могли бы на работе делом заниматься", "Военный спутник запущен, коды доступа внутри...", "Ну давай, посмотрим кто тут классный..."},
			{"Высокий приоритет мобильному юниту.", "Ох...", "Ого-го...", "Так, что тут у нас?", "В этом совершенно нет смысла...", "Что с нами стало...", "Тысяча чертей!", "Ведётся захват подозреваемого..."},
			{"Стоять! Не двигаться! Ты объявлен пидором дня, ", "Ого, вы посмотрите только! А пидор дня то - ", "Пидор дня обыкновенный, 1шт. - ", ".∧＿∧ \n( ･ω･｡)つ━☆・*。 \n⊂  ノ    ・゜+. \nしーＪ   °。+ *´¨) \n         .· ´¸.·*´¨) \n          (¸.·´ (¸.·'* ☆ ВЖУХ И ТЫ ПИДОР, ", "Ага! Поздравляю! Сегодня ты пидор - ", "Кажется, пидор дня - ", "Анализ завершен. Ты пидор, "},
		}
		message := messages[0][RandInt(0, len(messages[0])-1)]
		opts := &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeHTML}
		if context.Message.IsTopicMessage {
			opts.MessageThreadId = context.Message.MessageThreadId
		}
		sentMsg, err := bot.SendMessage(context.Message.Chat.Id, message, opts)
		if err != nil {
			return err
		}
		// Keep the draw locked until the public announcement is sent.
		for i := 1; i < 3; i++ {
			time.Sleep(2 * time.Second)
			message += "\n" + messages[i][RandInt(0, len(messages[i])-1)]
			// Cosmetic edits must not prevent the final notification.
			bot.EditMessageText(&gotgbot.EditMessageTextOpts{ChatId: context.Message.Chat.Id, MessageId: sentMsg.MessageId, Text: message, ParseMode: gotgbot.ParseModeHTML})
		}
		time.Sleep(2 * time.Second)
		final := messages[3][RandInt(0, len(messages[3])-1)] + gameMention(winner)
		_, err = bot.SendMessage(context.Message.Chat.Id, final, opts)
		return err
	}
	var winner gotgbot.User
	member, err := bot.GetChatMember(context.Message.Chat.Id, pidor.UserID, nil)
	if err == nil {
		winner = member.GetUser()
		if err := saveUser(&DB, winner); err != nil {
			return err
		}
	} else {
		winner.Id = pidor.UserID
		if err := gamePlayers().Where("p.id = ?", pidor.UserID).Scan(&winner).Error; err != nil {
			return err
		}
	}
	return Reply(fmt.Sprintf("Согласно моей информации, по результатам сегодняшнего розыгрыша пидор дня - %v!", gameMention(winner)), *context)
}
