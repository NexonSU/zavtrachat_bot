package main

// The update handlers the dispatcher runs for every message: user records, the album cache,
// the ban check, the stat counters, and the message removal helpers.

import (
	"bytes"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

const albumCacheTTL = 24 * time.Hour

type AlbumCache struct {
	mu      sync.Mutex
	groups  map[string][]int64
	updated map[string]time.Time
}

var ChatAlbumCache = &AlbumCache{
	groups:  make(map[string][]int64),
	updated: make(map[string]time.Time),
}

func (c *AlbumCache) add(groupID string, messageID int64, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if updated, ok := c.updated[groupID]; ok && now.Sub(updated) > albumCacheTTL {
		delete(c.updated, groupID)
		delete(c.groups, groupID)
	}
	if _, ok := c.updated[groupID]; !ok {
		for id, updated := range c.updated {
			if now.Sub(updated) > albumCacheTTL {
				delete(c.updated, id)
				delete(c.groups, id)
			}
		}
	}
	c.updated[groupID] = now
	if !slices.Contains(c.groups[groupID], messageID) {
		c.groups[groupID] = append(c.groups[groupID], messageID)
	}
}

func (c *AlbumCache) get(groupID string, now time.Time) []int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	updated, ok := c.updated[groupID]
	if !ok {
		return nil
	}
	if now.Sub(updated) > albumCacheTTL {
		delete(c.updated, groupID)
		delete(c.groups, groupID)
		return nil
	}
	return slices.Clone(c.groups[groupID])
}

// Remove message
func Remove(bot *gotgbot.Bot, context *ext.Context) error {
	var err error
	if context.EffectiveMessage.EphemeralMessageId != 0 {
		_, err = Bot.DeleteEphemeralMessage(context.EffectiveChat.Id, context.EffectiveMessage.ReceiverUser.Id, context.EffectiveMessage.EphemeralMessageId, nil)
	} else {
		_, err = Bot.DeleteMessage(context.EffectiveChat.Id, context.EffectiveMessage.MessageId, nil)
	}
	return err
}

func RemoveJoinMessageAndJoinUser(bot *gotgbot.Bot, context *ext.Context) error {
	Remove(bot, context)
	for _, user := range context.Message.NewChatMembers {
		context.EffectiveChat.Unban(bot, user.Id, nil)
	}
	return nil
}

func OnChatMember(bot *gotgbot.Bot, context *ext.Context) error {
	if context.EffectiveChat.Id == Config.ReserveChat {
		bot.UnbanChatMember(context.EffectiveChat.Id, context.ChatMember.From.Id, nil)
	}
	//User update
	// GetUser() returns a value; gorm needs an addressable pointer, so copy
	// it into a local variable first (passing the value directly panics in
	// the create callback: "reflect.Value.SetInt using unaddressable value").
	chatUser := context.ChatMember.NewChatMember.GetUser()
	if err := saveUser(&DB, chatUser); err != nil {
		ErrorReporting(err)
	}
	return nil
}

func OnText(bot *gotgbot.Bot, context *ext.Context) error {
	if context.Message == nil || context.Message.From == nil {
		return nil
	}
	if handled, err := predAdminInput(bot, context); handled {
		return err
	}
	if context.EffectiveChat.Id == Config.ReserveChat {
		context.EffectiveMessage.Delete(bot, nil)
		if !IsAdminOrModer(context.EffectiveUser.Id) && bot.Id != context.EffectiveUser.Id {
			bot.UnbanChatMember(context.EffectiveChat.Id, context.EffectiveUser.Id, nil)
		}
	}

	if context.EffectiveMessage.MediaGroupId != "" {
		go CacheAlbumId(bot, context)
	}

	go CheckUserBan(bot, context)
	replyWithShchupatGIF(bot, context.Message)
	replyNishev(bot, context.Message)

	//User update
	if err := saveUser(&DB, *context.Message.From); err != nil {
		ErrorReporting(err)
	}

	if context.Message.Chat.Id != Config.Chat {
		return nil
	}

	//update StatsDays(1), StatsHours(2), StatsUsers(3), StatsWords(4), StatsWeekday(5)
	startOfDay := GetStartOfDay()
	timeNow := time.Now().Local()
	rows := make([]Stats, 0, 4)
	for _, counter := range []struct{ kind, id int64 }{
		{1, int64(timeNow.Day())}, {2, int64(timeNow.Hour())},
		{3, context.Message.From.Id}, {5, int64(timeNow.Weekday())},
	} {
		rows = append(rows, Stats{StatType: counter.kind, DayTimestamp: startOfDay, ContextID: counter.id, Count: 1})
	}
	if text := context.Message.Text; text != "" && text[0] != '/' {
		words, err := messageWordStats(text, startOfDay)
		if err != nil {
			return err
		}
		rows = append(rows, words...)
	}
	if s := context.Message.Sticker; s != nil && s.FileUniqueId != "" && s.Type != "custom_emoji" {
		return recordStatsSticker(&DB, context.Message, startOfDay, rows)
	}
	return statsAddBatchDB(&DB, rows)
}

func CacheAlbumId(bot *gotgbot.Bot, context *ext.Context) {
	if context.EffectiveMessage.MediaGroupId != "" {
		ChatAlbumCache.add(context.EffectiveMessage.MediaGroupId, context.EffectiveMessage.MessageId, time.Now())
	}
}

func CheckUserBan(bot *gotgbot.Bot, context *ext.Context) error {
	user, err := FindUserInMessage(*context.Message)
	if err != nil {
		return nil
	}
	cm, err := bot.GetChatMember(context.EffectiveChat.Id, user.Id, nil)
	if err != nil {
		return nil
	}
	mcm := cm.MergeChatMember()
	if mcm.Status == "left" {
		return Reply(fmt.Sprintf("%v не сможет ответить, т.к. вышел из чата.", MentionUser(&user)), *context)
	}
	if mcm.Status == "kicked" || (mcm.Status == "restricted" && !mcm.CanSendMessages) {
		reason := "умир"
		if mcm.Status == "kicked" {
			reason = "был забанен"
		}
		remaining := mcm.UntilDate - time.Now().Unix()
		deadline := "Ограничение бессрочное."
		if mcm.UntilDate != 0 {
			if remaining <= 0 {
				return nil
			}
			deadline = "Осталось " + formatDuration(remaining) + "."
		}
		return Reply(fmt.Sprintf("%v не сможет ответить, т.к. %s.\n%s", MentionUser(&user), reason, deadline), *context)
	}
	return nil
}

// Deny message on admin command
func Denied(bot *gotgbot.Bot, context *ext.Context) error {
	return Reply(GetNope(), *context)
}

func OnReaction(bot *gotgbot.Bot, context *ext.Context) error {
	if context.MessageReaction == nil {
		return nil
	}
	if len(context.MessageReaction.NewReaction) == 0 {
		return nil
	}

	statsIncrease(6, GetStartOfDay(), context.MessageReaction.MessageId)

	return nil
}

const shchupatGIF = "CgACAgIAAx0EReJGYgABQWStaugypHVPB10OnVZd4Q_L0nXqqpcAAgwRAAKEp7lKqKkocsx-ZdM9BA"

var shchupatWord = regexp.MustCompile(`(?i)(?:^|[^\pL\pM\pN_])((?:по|о|на|про|при|под|вы|за|пере|до|от)?щуп(?:ать|ал[аио]?|а(?:ю|ешь|ет|ем|ете|ют)|ай(?:те)?|ая|ав(?:ши|ш(?:ий|ая|ее|ие))?)(?:ся|сь)?)(?:$|[^\pL\pM\pN_])`)

// replyBudget limits a word trigger to three replies per rolling hour.
type replyBudget struct {
	mu   sync.Mutex
	last [3]time.Time
}

func (b *replyBudget) take(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	if now.Sub(b.last[0]) < time.Hour {
		return false
	}
	copy(b.last[:], b.last[1:])
	b.last[len(b.last)-1] = now
	return true
}

var shchupatReplies replyBudget

func replyWithShchupatGIF(bot *gotgbot.Bot, msg *gotgbot.Message) {
	if msg.Chat.Id != Config.Chat || (msg.Chat.Type != "group" && msg.Chat.Type != "supergroup") || msg.From.IsBot || msg.EphemeralMessageId != 0 {
		return
	}
	switch strings.ToLower(msg.From.Username) {
	case "shaikhulud", "zombak", "timurse":
		return
	}
	text := msg.GetText()
	match := shchupatWord.FindStringSubmatchIndex(text)
	if match == nil {
		return
	}
	if !shchupatReplies.take(time.Now()) {
		return
	}

	word := text[match[2]:match[3]]
	reply := wordQuoteParameters(msg, text, word, match[2])

	_, err := bot.SendAnimation(msg.Chat.Id, gotgbot.InputFileByID(shchupatGIF), &gotgbot.SendAnimationOpts{
		MessageThreadId: msg.MessageThreadId,
		ReplyParameters: reply,
	})
	if err != nil {
		slog.Warn("could not send shchupat GIF", "chat_id", msg.Chat.Id, "message_id", msg.MessageId)
	}
}

// wordQuoteParameters builds a reply that quotes word = text[start:] of the
// message text, clipping the message's formatting entities to the quoted range.
func wordQuoteParameters(msg *gotgbot.Message, text, word string, start int) *gotgbot.ReplyParameters {
	position := int64(len(utf16.Encode([]rune(text[:start]))))
	reply := &gotgbot.ReplyParameters{
		MessageId:     msg.MessageId,
		Quote:         word,
		QuotePosition: position,
	}
	end := position + int64(betTextUnits(word))
	for _, entity := range msg.GetEntities() {
		switch entity.Type {
		case "bold", "italic", "underline", "strikethrough", "spoiler", "custom_emoji", "date_time":
			entityStart := max(position, entity.Offset)
			entityStop := min(end, entity.Offset+entity.Length)
			if entityStart < entityStop {
				entity.Offset = entityStart - position
				entity.Length = entityStop - entityStart
				reply.QuoteEntities = append(reply.QuoteEntities, entity)
			}
		}
	}
	return reply
}

// nishevWord matches a whole word that contains "нишев" in any case, like
// "нишевость", "НИШЕВ" or "аннишевость". Word characters are letters, marks
// and digits, the same set the boundary checks treat as word-internal.
var nishevWord = regexp.MustCompile(`(?i)(?:^|[^\pL\pM\pN_])([\p{L}\p{M}\p{N}]*нишев[\p{L}\p{M}\p{N}]*)(?:$|[^\pL\pM\pN_])`)

// nishevInside finds the "нишев" root inside a matched word, in any case.
var nishevInside = regexp.MustCompile(`(?i)нишев`)

var nishevReplies replyBudget

// replyNishev sends an animal card with the transformed word, quoting the
// original word. It has its own three-replies-per-hour limit.
func replyNishev(bot *gotgbot.Bot, msg *gotgbot.Message) {
	replyNishevWithRenderer(bot, msg, renderRandomNishevCard)
}

func replyNishevWithRenderer(bot *gotgbot.Bot, msg *gotgbot.Message, render func(string) ([]byte, error)) {
	if msg.Chat.Id != Config.Chat || (msg.Chat.Type != "group" && msg.Chat.Type != "supergroup") || msg.From.IsBot || msg.EphemeralMessageId != 0 {
		return
	}
	text := msg.GetText()
	match := nishevWord.FindStringSubmatchIndex(text)
	if match == nil {
		return
	}
	if !nishevReplies.take(time.Now()) {
		return
	}
	word := text[match[2]:match[3]]
	replacement := replaceNishev(word)
	reply := wordQuoteParameters(msg, text, word, match[2])
	card, err := render(replacement)
	if err != nil {
		slog.Warn("could not render nishev card", "error", err, "chat_id", msg.Chat.Id, "message_id", msg.MessageId)
		_, err = bot.SendMessage(msg.Chat.Id, replacement, &gotgbot.SendMessageOpts{
			ParseMode:       gotgbot.ParseModeHTML,
			MessageThreadId: msg.MessageThreadId,
			ReplyParameters: reply,
		})
	} else {
		_, err = bot.SendPhoto(msg.Chat.Id, gotgbot.InputFileByReader("nishev.jpg", bytes.NewReader(card)), &gotgbot.SendPhotoOpts{
			MessageThreadId: msg.MessageThreadId,
			ReplyParameters: reply,
		})
	}
	if err != nil {
		slog.Warn("could not send nishev reply", "chat_id", msg.Chat.Id, "message_id", msg.MessageId)
	}
}

// huishevVariant returns "хуишев" spelled with the case pattern of src, the
// matched "нишев" substring: all caps stays all caps, a leading capital gives
// "Хуишев", everything else is lowercase.
func huishevVariant(src string) string {
	srcRunes := []rune(src)
	allUpper := true
	for _, r := range srcRunes {
		if !unicode.IsUpper(r) {
			allUpper = false
			break
		}
	}
	switch {
	case allUpper:
		return "ХУИШЕВ"
	case unicode.IsUpper(srcRunes[0]):
		return "Хуишев"
	default:
		return "хуишев"
	}
}

// replaceNishev swaps the first "нишев" inside word for a case-matched
// "хуишев": "нишевость" becomes "хуишевость", "НИШЕВ" becomes "ХУИШЕВ".
func replaceNishev(word string) string {
	loc := nishevInside.FindStringIndex(word)
	if loc == nil {
		return word
	}
	return word[:loc[0]] + huishevVariant(word[loc[0]:loc[1]]) + word[loc[1]:]
}
