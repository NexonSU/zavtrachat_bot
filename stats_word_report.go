package main

import (
	"fmt"
	"html"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/neonxp/StemmerRu"
	"gorm.io/gorm"
)

const wordReportUsage = "Укажите одно слово, например <code>/stats word игра</code>."

func statsWordReport(bot *gotgbot.Bot, ctx *ext.Context, args []string) error {
	chat := ctx.EffectiveChat
	if chat == nil || ctx.EffectiveUser == nil || ctx.Message == nil || ctx.Message.SenderChat != nil {
		return nil
	}
	if chat.Id != Config.Chat || (chat.Type != "group" && chat.Type != "supergroup") {
		return sendZBHelp(bot, ctx, "Отчёт по слову доступен только в основном чате.")
	}
	if len(args) != 1 || utf8.RuneCountInString(args[0]) > 128 {
		return sendZBHelp(bot, ctx, wordReportUsage)
	}
	words := statsTokens(args[0])
	if len(words) != 1 {
		return sendZBHelp(bot, ctx, wordReportUsage)
	}
	word := words[0]
	days, err := wordReportDays(&DB, word)
	if err != nil {
		return err
	}
	if len(days) == 0 {
		return sendZBHelp(bot, ctx, "По этому слову пока нет данных.")
	}
	return sendZBHelp(bot, ctx, formatWordReport(word, days))
}

// Do not call lookupStatsWord here: it inserts unknown words. Keep the
// dictionary ID grouping of /stats words. If a legacy stem has several
// IDs, use the one with the largest raw total rather than adding them up.
func wordReportDays(db *gorm.DB, word string) ([]wordDay, error) {
	var days []wordDay
	err := db.Raw(`
 SELECT s.day_timestamp, s.count AS uses, COALESCE(m.messages,0) AS messages
 FROM stats s
 LEFT JOIN (
   SELECT day_timestamp, SUM(count) AS messages FROM stats
   WHERE stat_type=3 GROUP BY day_timestamp
 ) m ON m.day_timestamp=s.day_timestamp
 WHERE s.stat_type=4 AND s.context_id=(
   SELECT w.id FROM stats_words w JOIN stats t ON t.context_id=w.id
   WHERE w.short_word=? AND t.stat_type=4
   GROUP BY w.id ORDER BY SUM(t.count) DESC, w.id LIMIT 1
 )
 ORDER BY s.count DESC, s.day_timestamp DESC`, StemmerRu.Stem(word)).Scan(&days).Error
	return days, err
}

// Days are ordered by raw count, with the most recent date first on ties.
func formatWordReport(word string, days []wordDay) string {
	p := profileWord(days)
	var total, score, peaks int64
	var changed int
	var detail strings.Builder
	for i, d := range days {
		count, why := p.adjust(d)
		total += d.Uses
		score += count
		if count < d.Uses {
			changed++
		}
		if i >= 10 {
			continue
		}
		peaks += d.Uses
		messages := "нет данных"
		if d.Messages > 0 {
			messages = fmt.Sprint(d.Messages)
		}
		fmt.Fprintf(&detail, "%s · %d → %d · сообщений: %s\n<i>%s</i>\n", time.Unix(d.DayTimestamp, 0).Format("02.01.2006"), d.Uses, count, messages, why)
	}
	var out strings.Builder
	fmt.Fprintf(&out, "<b>«%s» и формы с той же основой</b>\nЗа всё время · основной чат\n\n", html.EscapeString(word))
	fmt.Fprintf(&out, "Употреблений: %d\nПосле сглаживания: %d\nДней с упоминаниями: %d\n", total, score, len(days))
	fmt.Fprintf(&out, "Медиана за активный день: %g\nМаксимум за день: %d\n", p.median, days[0].Uses)
	fmt.Fprintf(&out, "Доля пиковых дней (%d): %.1f%%\n", min(10, len(days)), 100*float64(peaks)/float64(max(1, total)))
	fmt.Fprintf(&out, "Порог для аномальных пиков: %.0f\nДней с коррекцией: %d\n\n", p.limit, changed)
	out.WriteString("<b>Пиковые дни</b> · всего → учтено\n")
	out.WriteString(detail.String())
	return out.String()
}
