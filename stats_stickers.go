package main

import (
	"context"
	"fmt"
	"html"
	"regexp"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const stickerStatType int64 = 10

type StatsSticker struct {
	ID            int64  `gorm:"primaryKey;autoIncrement"`
	FileUniqueID  string `gorm:"uniqueIndex;not null"`
	FileID        string
	SetName       string `gorm:"index"`
	SetTitle      string
	LastMessageID int64
}

// Keep the latest message even when handlers finish out of order. The
// dictionary row, sticker count and normal message counters commit together.
func recordStatsSticker(db *gorm.DB, msg *gotgbot.Message, day int64, rows []Stats) error {
	s := msg.Sticker
	row := StatsSticker{FileUniqueID: s.FileUniqueId, FileID: s.FileId, SetName: s.SetName, LastMessageID: msg.MessageId}
	return db.Transaction(func(tx *gorm.DB) error {
		newer := "excluded.last_message_id > stats_stickers.last_message_id"
		updates := map[string]any{}
		for _, col := range []string{"file_id", "last_message_id"} {
			updates[col] = gorm.Expr("CASE WHEN " + newer + " THEN excluded." + col + " ELSE stats_stickers." + col + " END")
		}
		// Some deliveries omit the set. Keep a known set in that case.
		replaceSet := "excluded.set_name <> '' AND (stats_stickers.set_name = '' OR " + newer + ")"
		updates["set_name"] = gorm.Expr("CASE WHEN " + replaceSet + " THEN excluded.set_name ELSE stats_stickers.set_name END")
		updates["set_title"] = gorm.Expr("CASE WHEN " + replaceSet + " AND excluded.set_name <> stats_stickers.set_name THEN '' ELSE stats_stickers.set_title END")
		conflict := clause.OnConflict{
			Columns:   []clause.Column{{Name: "file_unique_id"}},
			DoUpdates: clause.Assignments(updates),
		}
		returnID := clause.Returning{Columns: []clause.Column{{Name: "id"}}}
		if err := tx.Clauses(conflict, returnID).Create(&row).Error; err != nil {
			return err
		}
		rows = append(rows, Stats{StatType: stickerStatType, DayTimestamp: day, ContextID: row.ID, Count: 1})
		return statsAddBatchDB(tx, rows)
	})
}

var statsSetName = regexp.MustCompile("^[A-Za-z0-9_]{1,64}$")

type stickerRank struct {
	SetName, SetTitle    string
	LastMessageID, Total int64
}

func replyStickerStats(bot *gotgbot.Bot, ctx *ext.Context, packs bool, title, period, where string, args []any) error {
	query := DB.Table("stats").Joins("JOIN stats_stickers AS s ON s.id = stats.context_id").Where(where, args...)
	if packs {
		query = query.Select("s.set_name, MAX(s.set_title) AS set_title, SUM(stats.count) AS total").Where("s.set_name <> ''").Group("s.set_name").Order("total DESC, s.set_name")
	} else {
		query = query.Select("s.set_name, s.set_title, s.last_message_id, SUM(stats.count) AS total").Group("s.id, s.set_name, s.set_title, s.last_message_id").Order("total DESC, s.id")
	}
	var rows []stickerRank
	if err := query.Limit(10).Scan(&rows).Error; err != nil {
		return err
	}
	if len(rows) == 0 {
		return Reply("Пока нет данных для топа "+title+".", *ctx)
	}

	// Resolve titles only for visible packs. Bound the total wait and keep
	// usable short-name links when the Bot API is unavailable.
	lookup, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	titles := map[string]string{}
	for _, r := range rows {
		if r.SetTitle != "" {
			titles[r.SetName] = r.SetTitle
		}
	}
	var text strings.Builder
	fmt.Fprintf(&text, "Топ-10 %s %s:\n\n", title, period)
	for i, r := range rows {
		var links []string
		if !packs {
			links = append(links, fmt.Sprintf("<a href=\"%s\">Стикер</a>", chatMessageLink(Config.Chat, r.LastMessageID)))
		}
		if statsSetName.MatchString(r.SetName) {
			label, ok := titles[r.SetName]
			if !ok {
				label = r.SetName
				if lookup.Err() == nil {
					if set, err := bot.GetStickerSetWithContext(lookup, r.SetName, nil); err == nil && set != nil && set.Title != "" {
						label = set.Title
						// Cache is optional. Failed writes leave the report usable.
						DB.Model(&StatsSticker{}).Where("set_name = ? AND set_title = ''", r.SetName).Update("set_title", label)
					}
				}
				titles[r.SetName] = label
			}
			links = append(links, fmt.Sprintf("<a href=\"https://t.me/addstickers/%s\">%s</a>", r.SetName, html.EscapeString(label)))
		} else if packs {
			links = append(links, html.EscapeString(r.SetName))
		}
		fmt.Fprintf(&text, "%d. %s — %d %s\n", i+1, strings.Join(links, " · "), r.Total, ruPlural(r.Total, "раз", "раза", "раз"))
	}
	return Reply(text.String(), *ctx)
}
