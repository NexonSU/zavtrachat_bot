package main

import (
	"fmt"
	"html"
	"strconv"
	"strings"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"gorm.io/gorm"
)

// Prefer the profile updated by incoming messages. An empty username means
// the handle was removed, so only fall back when the whole profile is absent.
func gamePlayers() *gorm.DB {
	return DB.Table("pidor_lists AS p").
		Joins("LEFT JOIN users AS u ON u.id = p.id").
		Select(`p.id, COALESCE(CASE WHEN u.id IS NULL THEN p.username ELSE u.username END, '') AS username,
 COALESCE(CASE WHEN u.id IS NULL THEN p.first_name ELSE u.first_name END, '') AS first_name,
 COALESCE(CASE WHEN u.id IS NULL THEN p.last_name ELSE u.last_name END, '') AS last_name`)
}

func gameName(u gotgbot.User) string {
	name := strings.TrimSpace(UserName(&u))
	if name == "" {
		return strconv.FormatInt(u.Id, 10)
	}
	return html.EscapeString(name)
}

func gameMention(u gotgbot.User) string {
	return fmt.Sprintf(`<a href="tg://user?id=%d">%s</a>`, u.Id, gameName(u))
}

func gameRanking(stats *gorm.DB) *gorm.DB {
	totals := stats.Select("user_id, COUNT(*) AS wins").Group("user_id")
	return DB.Table("(?) AS player", gamePlayers()).
		Joins("JOIN (?) AS scores ON scores.user_id = player.id", totals).
		Select("player.*, scores.wins").Order("scores.wins DESC, player.id").Limit(10)
}
