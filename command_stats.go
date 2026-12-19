package main

import (
	"fmt"
	"html"
	"strconv"
	"strings"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"gorm.io/gorm"
)

// statsTopKinds maps the /stats argument to the stat type it ranks and the
// title of the top. Aliases share the stat type but keep their own wording:
// likes/reactions, mutes/blessings, mutetime/blesstime.
var statsTopKinds = map[string]struct {
	statType int64
	title    string
}{
	"saves":        {salvationStatType, "по спасениям"},
	"likes":        {6, "по лайкам"},
	"reactions":    {6, "по лайкам"},
	"mutes":        {8, "по смертям"},
	"blessings":    {8, "по блесингам"},
	"mutetime":     {7, "по времени в муте"},
	"blesstime":    {7, "по времени в блесинге"},
	"messages":     {3, "по числу сообщений"},
	"words":        {4, "по словам"},
	"stickers":     {stickerStatType, "стикеров"},
	"stickerpacks": {stickerStatType, "наборов стикеров"},
}

// chatMessageLink builds a t.me link to a message of the chat: private
// chats use the numeric "c/" form with the -100 prefix stripped.
func chatMessageLink(chatID int64, messageID int64) string {
	return fmt.Sprintf("https://t.me/c/%v/%v", strings.TrimPrefix(strconv.FormatInt(chatID, 10), "-100"), messageID)
}

// StatsTop answers /stats <top> [day|week] with a top-10 from the stats
// table: likes (stat type 6, counted per message), deaths (stat type 8),
// mute time in seconds (stat type 7), messages (stat type 3) and words
// (stat type 4, context_id is the StatsWords id). Without arguments it
// replies with the list of tops.
func StatsTop(bot *gotgbot.Bot, context *ext.Context) error {
	// context.Args() starts with the command itself: args[1] is the top,
	// args[2] the optional period.
	args := context.Args()
	if len(args) < 2 || args[1] == "" {
		return Reply("Топы: <code>/stats likes</code>, <code>/stats mutes</code>, <code>/stats mutetime</code>, <code>/stats messages</code>, <code>/stats words</code>, <code>/stats saves</code>, <code>/stats stickers</code>, <code>/stats stickerpacks</code>\nПериод: <code>day</code> (сутки) или <code>week</code> (неделя), без периода — за всё время.", *context)
	}
	kind, ok := statsTopKinds[strings.ToLower(args[1])]
	if !ok {
		return Reply(fmt.Sprintf("Непонятный топ: <code>%v</code>.\nДоступные топы: likes, reactions, mutes, blessings, mutetime, blesstime, messages, words, saves, stickers, stickerpacks.", args[1]), *context)
	}
	where := "stat_type = ?"
	whereArgs := []any{kind.statType}
	period := "за всё время"
	if len(args) > 2 {
		switch strings.ToLower(args[2]) {
		case "day":
			where += " AND day_timestamp = ?"
			whereArgs = append(whereArgs, GetStartOfDay())
			period = "за сутки"
		case "week":
			where += " AND day_timestamp >= ?"
			whereArgs = append(whereArgs, GetStartOfDay()-6*86400)
			period = "за неделю"
		default:
			return Reply(fmt.Sprintf("Непонятный период: <code>%v</code>.\nПериод: <code>day</code> (сутки) или <code>week</code> (неделя).", args[2]), *context)
		}
	}

	if kind.statType == stickerStatType {
		return replyStickerStats(bot, context, strings.EqualFold(args[1], "stickerpacks"), kind.title, period, where, whereArgs)
	}

	type topRow struct {
		ContextID int64
		Total     int64
		Word      string
	}
	var rows []topRow
	var query *gorm.DB
	if kind.statType == 4 {
		// Words are keyed by the StatsWords id, so the top joins the
		// dictionary to show the word itself.
		query = DB.Table("stats").
			Select("stats.context_id", "SUM(stats.count) AS total", "stats_words.word").
			Joins("JOIN stats_words ON stats_words.id = stats.context_id").
			Where(where, whereArgs...).
			// Exclude stop words before ranking/limiting so lower-ranked
			// meaningful words can fill all ten places, including old data.
			Where("LOWER(stats_words.word) NOT IN ?", statsWordsStopList).
			Group("stats.context_id, stats_words.word")
		// Old counters include punctuation, numbers and links. Filter before LIMIT.
		query = query.Where("stats_words.word NOT LIKE ? AND stats_words.word NOT LIKE ? AND stats_words.word NOT LIKE ?", "%/%", "%@%", "%.%")
		if DB.Dialector.Name() == "postgres" {
			query = query.Where("stats_words.word ~ ?", "[[:alpha:]А-Яа-яЁё]")
		} else {
			query = query.Where("stats_words.word GLOB ?", "*[A-Za-zА-Яа-яЁё]*")
		}
	} else {
		query = DB.Model(&Stats{}).
			Select("context_id", "SUM(count) AS total").
			Where(where, whereArgs...).
			Group("context_id")
	}
	if err := query.Order("total DESC").Limit(10).Scan(&rows).Error; err != nil {
		return err
	}

	// Resolve all ranked users in one query; words and message links need no users.
	names := make(map[int64]string)
	if len(rows) > 0 && kind.statType != 4 && kind.statType != 6 {
		ids := make([]int64, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.ContextID)
		}
		var users []gotgbot.User
		if err := DB.Where("id IN ?", ids).Find(&users).Error; err != nil {
			return err
		}
		for _, user := range users {
			names[user.Id] = UserFullName(&user)
		}
	}

	var text strings.Builder
	fmt.Fprintf(&text, "Топ-10 %v %v:\n\n", kind.title, period)
	if kind.statType == 4 && len(rows) == 0 {
		text.WriteString("Пока нет слов для топа.\n")
	}
	for i, row := range rows {
		name := strconv.FormatInt(row.ContextID, 10)
		if fullName, ok := names[row.ContextID]; ok {
			name = html.EscapeString(fullName)
		}
		var value string
		switch kind.statType {
		case 6:
			// Reactions are counted per message: rank the messages
			// themselves with a link into the chat.
			name = fmt.Sprintf("<a href=\"%v\">сообщение</a>", chatMessageLink(context.EffectiveChat.Id, row.ContextID))
			value = fmt.Sprintf("%d %v", row.Total, ruPlural(row.Total, "лайк", "лайка", "лайков"))
		case salvationStatType:
			value = fmt.Sprintf("%d %v", row.Total, ruPlural(row.Total, "спасение", "спасения", "спасений"))
		case 8:
			value = fmt.Sprintf("%d %v", row.Total, ruPlural(row.Total, "смерть", "смерти", "смертей"))
		case 7:
			value = formatDuration(row.Total)
		case 3:
			value = fmt.Sprintf("%d %v", row.Total, ruPlural(row.Total, "сообщение", "сообщения", "сообщений"))
		case 4:
			name = html.EscapeString(statsLemma(row.Word))
			value = fmt.Sprintf("%d %v", row.Total, ruPlural(row.Total, "раз", "раза", "раз"))
		}
		fmt.Fprintf(&text, "%v. %v - %v\n", i+1, name, value)
	}
	return Reply(text.String(), *context)
}
