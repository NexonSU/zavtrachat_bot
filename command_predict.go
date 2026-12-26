package main

import (
	"errors"
	"log/slog"
	"strconv"
	"strings"

	tg "github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"gorm.io/gorm"
)

func parsePrediction(data string) (predAction, bool) {
	data, token, has := strings.Cut(data, "@")
	var x predAction
	if has {
		t, err := strconv.ParseInt(token, 10, 64)
		if err != nil || t <= 0 {
			return x, false
		}
		x.token = t
	}
	parts := strings.Split(data, ":")
	if len(parts) < 3 || len(parts) > 6 || parts[0] != "pd" {
		return x, false
	}
	x.op = parts[1]
	fields := []*int{&x.year, &x.a, &x.b, &x.c}
	for i, part := range parts[2:] {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 || n > 1<<53 {
			return x, false
		}
		*fields[i] = n
	}
	if x.year > 9999 || x.a > 1000000 || x.c > 1000000 || x.op != "person" && x.b > 1000000 {
		return x, false
	}
	return x, true
}
func predictCommand(bot *tg.Bot, ctx *ext.Context) error {
	return predictRoute(bot, ctx, predAction{op: "menu"})
}
func predictPublicCommand(bot *tg.Bot, ctx *ext.Context) error {
	return predictRoute(bot, ctx, predAction{op: "public"})
}
func predictAdminCommand(bot *tg.Bot, ctx *ext.Context) error {
	return predictRoute(bot, ctx, predAction{op: "home"})
}
func predictCallback(bot *tg.Bot, ctx *ext.Context) error {
	if ctx.CallbackQuery == nil {
		return nil
	}
	x, ok := parsePrediction(ctx.CallbackQuery.Data)
	if !ok {
		_, err := ctx.CallbackQuery.Answer(bot, nil)
		return err
	}
	return predictRoute(bot, ctx, x)
}
func predError(err error, private bool) predScreen {
	if errors.Is(err, predStale) || errors.Is(err, gorm.ErrRecordNotFound) {
		if private {
			return screen(0, "Экран устарел. Открой /predict_admin заново.")
		}
		return screen(0, "Экран устарел. Открой опрос заново.")
	}
	slog.Error("Ошибка прогнозов", "error", redactToken(err.Error()))
	return screen(0, "Не удалось обновить экран. Открой команду ещё раз и проверь сохранённые данные.")
}
func predAdminInput(bot *tg.Bot, ctx *ext.Context) (bool, error) {
	msg := ctx.Message
	if msg.Chat.Type != "private" || msg.Chat.Id != msg.From.Id || msg.Text == "" || strings.HasPrefix(msg.Text, "/") {
		return false, nil
	}
	// Don't query Telegram membership for unrelated private messages.
	var dialog predictionDialog
	result := DB.Select("admin").Where("admin = ? AND step IN ?", msg.From.Id, predInputSteps).Find(&dialog)
	if result.Error != nil {
		return true, result.Error
	}
	if result.RowsAffected == 0 {
		return false, nil
	}
	s, handled, err := predAdmin(bot, &DB, msg.From.Id, msg.MessageId, predAction{op: "input"}, "", msg.Text)
	if err != nil {
		s = predError(err, true)
		handled = true
	}
	if !handled || s.text == "" {
		return handled, nil
	}
	_, err = bot.SendMessage(msg.Chat.Id, s.text, &tg.SendMessageOpts{ReplyMarkup: s.keys})
	return true, err
}

// An outdated self-hosted server can silently ignore unknown sendMessage
// parameters. For ordinary messages verify support before sending anything.
func predPrivacySupported(bot *tg.Bot) bool {
	if Config.BotApiUrl == DefaultBotApiUrl {
		return true
	}
	commands, err := bot.GetMyCommands(&tg.GetMyCommandsOpts{Scope: tg.BotCommandScopeAllGroupChats{}})
	if err != nil {
		return false
	}
	for _, command := range commands {
		if command.Command == "predict" && command.IsEphemeral {
			return true
		}
	}
	return false
}

func predictRoute(bot *tg.Bot, ctx *ext.Context, x predAction) error {
	msg, user, cb := ctx.EffectiveMessage, ctx.EffectiveUser, ctx.CallbackQuery
	if cb != nil {
		defer func() { _, _ = cb.Answer(bot, nil) }()
	}
	if msg == nil || user == nil || user.Id <= 0 || user.IsBot {
		return nil
	}
	chat := msg.Chat.Id
	private := msg.Chat.Type == "private"
	var s predScreen
	var err error
	if private {
		if chat != user.Id || cb == nil && x.op != "home" {
			return nil
		}
		var raw string
		if cb != nil {
			raw = cb.Data
		}
		s, _, err = predAdmin(bot, &DB, user.Id, msg.MessageId, x, raw, "")
		if err != nil {
			s = predError(err, true)
		}
		if s.text == "" {
			return nil
		}
		if cb != nil {
			return predEdit(bot, chat, msg.MessageId, s)
		}
		_, err = bot.SendMessage(chat, s.text, &tg.SendMessageOpts{ReplyMarkup: s.keys})
		return err
	}
	if chat != Config.Chat || chat >= 0 || x.token != 0 {
		return nil
	}
	eph := msg.EphemeralMessageId
	if cb != nil && eph != 0 && (msg.ReceiverUser == nil || msg.ReceiverUser.Id != user.Id) {
		return nil
	}
	if cb != nil && eph == 0 {
		switch x.op {
		case "start", "mine", "stats", "players":
		default:
			return nil
		}
	}
	if cb == nil && msg.MessageId > 0 && (x.op == "menu" || x.op == "public") {
		// Legacy clients can send ordinary text. This cannot undo prior visibility.
		_, _ = msg.Delete(bot, nil)
	}
	if eph == 0 && !predPrivacySupported(bot) {
		return nil
	}
	switch x.op {
	case "close":
		if cb != nil && eph != 0 {
			_, err = bot.DeleteEphemeralMessage(chat, user.Id, eph, nil)
		}
		return err
	case "public", "invite", "keep", "wipe", "restore":
		if !canManagePredictions(bot, user.Id) {
			return nil
		}
		s, err = predPublic(bot, &DB, msg, x)
	case "menu", "vote", "start", "mine", "next", "stats", "players", "person":
		s, err = predPersonal(&DB, *user, x)
	default:
		return nil
	}
	if err != nil {
		s = predError(err, false)
	}
	s.add("Закрыть", "close")
	if cb != nil && eph != 0 {
		_, err = bot.EditEphemeralMessageText(chat, user.Id, eph, &tg.EditEphemeralMessageTextOpts{Text: s.text, ReplyMarkup: s.keys})
		if err == nil || strings.Contains(err.Error(), "message is not modified") {
			return nil
		}
		// Reopen via /predict if Telegram has already discarded the overlay.
		return err
	}
	params := &tg.EphemeralMessageParameters{ReceiverUserId: user.Id}
	if cb != nil {
		params.CallbackQueryId = cb.Id
		params.ReplaceCallbackQueryMessage = true
	}
	opts := &tg.SendMessageOpts{EphemeralMessageParameters: params, ReplyMarkup: s.keys}
	if msg.IsTopicMessage {
		opts.MessageThreadId = msg.MessageThreadId
	}
	_, err = bot.SendMessage(chat, s.text, opts)
	return err
}
