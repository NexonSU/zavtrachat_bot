package main

import (
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"gorm.io/gorm"
)

// Public archive (user 0) and private scorecards survive a restart. Game
// wounds never increase the death multiplier of the two-player roulette.
type StandoffResult struct {
	ChatID                                     int64 `gorm:"primaryKey;autoIncrement:false"`
	MessageID                                  int64 `gorm:"primaryKey;autoIncrement:false"`
	UserID                                     int64 `gorm:"primaryKey;autoIncrement:false;index"`
	Body                                       string
	Hosted, Sole, Shots, Hits, Wounds, Minutes int
}

type StandoffHit struct {
	ID                      int64 `gorm:"primaryKey"`
	Shooter                 int64 `gorm:"index"`
	Target                  int64 `gorm:"index"`
	ShooterName, TargetName string
}

func (v volley) save(chat, msg, host int64, archive string, personal []string) error {
	results := []StandoffResult{{ChatID: chat, MessageID: msg, Body: archive}}
	_, _, safe, _ := v.tally()
	var hits []StandoffHit
	var stats []Stats
	day := GetStartOfDay()
	for i, p := range v.players {
		row := StandoffResult{ChatID: chat, MessageID: msg, UserID: p.id, Shots: p.shots, Hits: p.hits, Wounds: p.wounds, Minutes: p.minutes}
		if host == p.id {
			row.Hosted = 1
		}
		if safe == 1 && p.wounds == 0 {
			row.Sole = 1
		}
		row.Body = fmt.Sprintf("🔎 %s\nПопаданий по другим — %d из %d · в себя — %d\n%s", p.outcome(), p.hits, p.shots, p.self, personal[i])
		results = append(results, row)
		if p.minutes > 0 {
			stats = append(stats, Stats{ContextID: p.id, StatType: 7, DayTimestamp: day, Count: int64(60 * p.minutes)}, Stats{ContextID: p.id, StatType: 8, DayTimestamp: day, Count: 1})
		}
	}
	for _, s := range v.shots {
		if s.victim < 0 || s.victim == s.from {
			continue
		}
		a, b := v.players[s.from], v.players[s.victim]
		hits = append(hits, StandoffHit{Shooter: a.id, Target: b.id, ShooterName: a.name, TargetName: b.name})
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.CreateInBatches(results, 100).Error; err != nil {
			return err
		}
		if len(hits) > 0 {
			if err := tx.CreateInBatches(hits, 100).Error; err != nil {
				return err
			}
		}
		for len(stats) > 0 {
			n := min(500, len(stats))
			if err := statsAddBatchDB(tx, stats[:n]); err != nil {
				return err
			}
			stats = stats[n:]
		}
		return nil
	})
}

func standoffStats(id int64) (string, error) {
	var t struct{ Games, Hosted, Sole, Shots, Hits, Wounds, Minutes, Safe int }
	err := DB.Model(&StandoffResult{}).Where("user_id = ?", id).Select(`COUNT(*) games, SUM(hosted) hosted, SUM(sole) sole,
 SUM(shots) shots, SUM(hits) hits, SUM(wounds) wounds, SUM(minutes) minutes,
 SUM(CASE WHEN wounds=0 THEN 1 ELSE 0 END) AS safe`).Group("user_id").Scan(&t).Error
	if err != nil || t.Games == 0 {
		return "", err
	}
	out := fmt.Sprintf("🔫 <b>Мексиканские дуэли</b>\nИгр — %d · организовано — %d\nБез ранений — %d · единственный выживший — %d\nВыстрелов — %d · попаданий по другим — %d (%.1f%%)\nРанений — %d · мьют — %d мин", t.Games, t.Hosted, t.Safe, t.Sole, t.Shots, t.Hits, 100*float64(t.Hits)/float64(max(1, t.Shots)), t.Wounds, t.Minutes)
	for _, pair := range []struct{ by, other, label string }{{"target", "shooter", "Чаще всего в тебя попадает"}, {"shooter", "target", "Любимая мишень"}} {
		var top struct {
			Name string
			N    int
		}
		err := DB.Model(&StandoffHit{}).Where(pair.by+" = ?", id).Select("MAX(" + pair.other + "_name) AS name, COUNT(*) AS n").Group(pair.other).Order("n DESC, " + pair.other).Limit(1).Scan(&top).Error
		if err != nil {
			return "", err
		}
		if top.N > 0 {
			out += fmt.Sprintf("\n%s — %s (%d)", pair.label, html.EscapeString(top.Name), top.N)
		}
	}
	return out, nil
}

func standoffDetails(bot *gotgbot.Bot, ctx *ext.Context, action string) error {
	m, u := ctx.EffectiveMessage, ctx.EffectiveUser
	answer := func(text string) error {
		_, err := ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: text})
		return err
	}
	parts := strings.Split(action, ":")
	msg, page := m.MessageId, 0
	if len(parts) == 3 {
		var err error
		msg, err = strconv.ParseInt(parts[1], 10, 64)
		if err != nil || m.EphemeralMessageId == 0 || m.ReceiverUser == nil || m.ReceiverUser.Id != u.Id {
			return answer("Эта страница недоступна.")
		}
		page, err = strconv.Atoi(parts[2])
		if err != nil || page < 0 {
			return answer("Нет такой страницы.")
		}
	} else if len(parts) != 1 || m.EphemeralMessageId != 0 {
		return answer("Открой итоги игры.")
	}
	owner := int64(0)
	if parts[0] == "me" {
		owner = u.Id
	} else if parts[0] != "log" {
		return answer("Кнопка устарела.")
	}
	var row StandoffResult
	err := DB.Where("chat_id = ? AND message_id = ? AND user_id = ?", m.Chat.Id, msg, owner).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return answer("Нет записи. Личный отчёт доступен только участникам.")
	}
	if err != nil {
		return err
	}
	pages := splitTelegramText(row.Body)
	if page >= len(pages) {
		return answer("Нет такой страницы.")
	}
	if err := answer(""); err != nil {
		return err
	}
	var buttons []gotgbot.InlineKeyboardButton
	for _, delta := range []int{-1, 1} {
		next := page + delta
		if next < 0 || next >= len(pages) {
			continue
		}
		arrow := "Далее →"
		if delta < 0 {
			arrow = "← Назад"
		}
		buttons = append(buttons, gotgbot.InlineKeyboardButton{Text: arrow, CallbackData: fmt.Sprintf("ms:%s:%d:%d", parts[0], msg, next)})
	}
	kb := gotgbot.InlineKeyboardMarkup{}
	text := pages[page]
	if len(buttons) > 0 {
		kb.InlineKeyboard = [][]gotgbot.InlineKeyboardButton{buttons}
		text = fmt.Sprintf("%d / %d\n%s", page+1, len(pages), text)
	}
	if m.EphemeralMessageId != 0 {
		_, err = bot.EditEphemeralMessageText(m.Chat.Id, u.Id, m.EphemeralMessageId, &gotgbot.EditEphemeralMessageTextOpts{Text: text, ReplyMarkup: kb})
	} else {
		_, err = bot.SendMessage(m.Chat.Id, text, &gotgbot.SendMessageOpts{EphemeralMessageParameters: &gotgbot.EphemeralMessageParameters{ReceiverUserId: u.Id}, ReplyMarkup: kb, MessageThreadId: m.MessageThreadId})
	}
	return err
}
