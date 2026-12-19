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
	report, err := loadWordReport(&DB, word)
	if err != nil {
		return err
	}
	if len(report.days) == 0 {
		return sendZBHelp(bot, ctx, "По этому слову пока нет данных.")
	}
	return sendZBHelp(bot, ctx, formatWordReport(word, report, time.Now()))
}

type wordReport struct {
	stored, stem string
	days         []wordDay
}

// Do not call lookupStatsWord here: it inserts unknown words. Keep the
// dictionary ID grouping of /stats words. If a legacy stem has several
// IDs, use the one with the largest raw total rather than adding them up.
func loadWordReport(db *gorm.DB, word string) (wordReport, error) {
	var report wordReport
	rows, err := db.Raw(`
 SELECT s.day_timestamp, s.count, COALESCE(m.messages,0), dict.word, dict.short_word
 FROM stats s
 JOIN stats_words dict ON dict.id=s.context_id
 LEFT JOIN (
   SELECT day_timestamp, SUM(count) AS messages FROM stats
   WHERE stat_type=3 GROUP BY day_timestamp
 ) m ON m.day_timestamp=s.day_timestamp
 WHERE s.stat_type=4 AND s.context_id=(
   SELECT w.id FROM stats_words w JOIN stats t ON t.context_id=w.id
   WHERE w.short_word=? AND t.stat_type=4
   GROUP BY w.id ORDER BY SUM(t.count) DESC, w.id LIMIT 1
 )
 ORDER BY s.count DESC, s.day_timestamp DESC`, StemmerRu.Stem(word)).Rows()
	if err != nil {
		return wordReport{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var day wordDay
		if err := rows.Scan(&day.DayTimestamp, &day.Uses, &day.Messages, &report.stored, &report.stem); err != nil {
			return wordReport{}, err
		}
		report.days = append(report.days, day)
	}
	return report, rows.Err()
}

// Days are ordered by raw count, with the most recent date first on ties.
func formatWordReport(word string, report wordReport, now time.Time) string {
	days := report.days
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
	writeWordHistory(&out, report, now)
	out.WriteString("<b>Пиковые дни</b> · всего → учтено\n")
	out.WriteString(detail.String())
	return out.String()
}

// Report raw counts using the bot's calendar. 9f4f759 dates the code
// change, not the database cutover, so keep that whole day separate.
func writeWordHistory(out *strings.Builder, report wordReport, now time.Time) {
	loc := now.Location()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	next := today.AddDate(0, 0, 1).Unix()
	start := [...]int64{today.AddDate(0, 0, -6).Unix(), today.AddDate(0, 0, -29).Unix(), today.AddDate(0, 0, -89).Unix()}
	reference := time.Date(2025, 12, 16, 0, 0, 0, 0, loc)
	after := reference.AddDate(0, 0, 1).Unix()
	var recent [3]int64
	var before, onDate, later int64
	first, last := report.days[0].DayTimestamp, report.days[0].DayTimestamp
	annual := make(map[int]int64)
	for _, day := range report.days {
		ts := day.DayTimestamp
		first = min(first, ts)
		last = max(last, ts)
		annual[time.Unix(ts, 0).In(loc).Year()] += day.Uses
		for i, since := range start {
			if ts >= since && ts < next {
				recent[i] += day.Uses
			}
		}
		switch {
		case ts < reference.Unix():
			before += day.Uses
		case ts < after:
			onDate += day.Uses
		default:
			later += day.Uses
		}
	}
	firstDate, lastDate := time.Unix(first, 0).In(loc), time.Unix(last, 0).In(loc)
	fmt.Fprintf(out, "Словоформа: <code>%s</code> · Основа: <code>%s</code>\n", html.EscapeString(report.stored), html.EscapeString(report.stem))
	fmt.Fprintf(out, "Первое упоминание: %s\nПоследнее упоминание: %s\n\n", firstDate.Format("02.01.2006"), lastDate.Format("02.01.2006"))
	out.WriteString("<b>Без сглаживания</b>\n")
	fmt.Fprintf(out, "7 дней: %d · 30 дней: %d · 90 дней: %d\n", recent[0], recent[1], recent[2])
	for year := firstDate.Year(); year <= max(lastDate.Year(), today.Year()); year++ {
		fmt.Fprintf(out, "%d год: %d\n", year, annual[year])
	}
	fmt.Fprintf(out, "\n<b>16.12.2025 · коммит о переходе на PostgreSQL</b>\nДо этой даты: %d · В этот день: %d · Позже: %d\n<i>Дата переноса базы не подтверждена.</i>\n\n", before, onDate, later)
}
