package main

import (
	"fmt"
	"html"
	"math"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"gorm.io/gorm"
)

const (
	popularityHalfLife  = 180
	popularityCountDays = 90
)

// Use calendar days, including across daylight saving changes.
func popularityDate(t time.Time) int64 {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400
}

func popularWordScorer(now time.Time) wordScorer {
	today := popularityDate(now)
	// A single request can see the same daily bucket for many different words.
	type factor struct {
		weight float64
		recent bool
	}
	cache := make(map[int64]factor)
	return func(days []wordDay) (float64, int64) {
		// The shared query loads full history in chronological order.
		// Ignore any future-dated rows, including during spike calibration.
		for len(days) > 0 && days[len(days)-1].DayTimestamp > now.Unix() {
			days = days[:len(days)-1]
		}
		profile := profileWord(days)
		var score float64
		var recent int64
		for _, day := range days {
			f, ok := cache[day.DayTimestamp]
			if !ok {
				age := today - popularityDate(time.Unix(day.DayTimestamp, 0).In(now.Location()))
				f = factor{math.Exp2(-float64(age) / popularityHalfLife), age < popularityCountDays}
				cache[day.DayTimestamp] = f
			}
			adjusted, _ := profile.adjust(day)
			score += float64(adjusted) * f.weight
			if f.recent {
				recent += day.Uses
			}
		}
		return score, recent
	}
}

func popularWordsTop(db *gorm.DB, now time.Time) ([]statsTopRow, error) {
	return rankWordsBy(db, "stat_type = ? AND day_timestamp <= ?", []any{4, now.Unix()}, popularWordScorer(now))
}

func PopularWords(bot *gotgbot.Bot, ctx *ext.Context) error {
	chat := ctx.EffectiveChat
	if chat == nil || ctx.EffectiveUser == nil || ctx.Message == nil || ctx.Message.SenderChat != nil {
		return nil
	}
	if chat.Id != Config.Chat || (chat.Type != "group" && chat.Type != "supergroup") {
		return sendZBHelp(bot, ctx, "Рейтинг слов доступен только в основном чате.")
	}
	rows, err := popularWordsTop(&DB, time.Now())
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return sendZBHelp(bot, ctx, "Пока нет слов для топа.")
	}
	var out strings.Builder
	fmt.Fprintf(&out, "<b>Топ-10 популярных слов</b>\nУпотребления за последние %d дней\n\n", popularityCountDays)
	for i, row := range rows {
		fmt.Fprintf(&out, "%d. %s — %d %s\n", i+1, html.EscapeString(statsLemma(row.Word)), row.Total, ruPlural(row.Total, "раз", "раза", "раз"))
	}
	fmt.Fprintf(&out, "\n<i>Порядок учитывает всю историю чата. Каждые %d дней вес упоминания уменьшается вдвое.</i>", popularityHalfLife)
	return sendZBHelp(bot, ctx, out.String())
}
