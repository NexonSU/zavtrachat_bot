package main

import (
	"fmt"
	"log/slog"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

// The bot serves one main chat. The running game owns this slot until its final edit.
var standoffLobby struct {
	sync.Mutex
	current *standoffGame
}

type standoffGame struct {
	chat, msg         int64
	host              gotgbot.User
	title             string
	entrance, closeup int
	scene             standoffScene
	until             time.Time
	roster            []fighter
}

func (g *standoffGame) register(user gotgbot.User, join bool) string {
	index := slices.IndexFunc(g.roster, func(p fighter) bool { return p.id == user.Id })
	if join {
		if index >= 0 {
			return "Ты уже в игре."
		}
		name := standoffText(UserFullName(&user), 24)
		if name == "" {
			name = "Игрок"
		}
		g.roster = append(g.roster, fighter{id: user.Id, name: name})
		return "Ты в игре. До начала можно соскочить."
	}
	if index < 0 {
		return "Тебя нет в списке."
	}
	g.roster = slices.Delete(g.roster, index, index+1)
	return "Ты вне игры."
}

func StandoffCallback(bot *gotgbot.Bot, ctx *ext.Context) error {
	m, u, q := ctx.EffectiveMessage, ctx.EffectiveUser, ctx.CallbackQuery
	if m == nil || u == nil || q == nil || u.IsBot || m.Chat.Id != Config.Chat || m.From == nil || m.From.Id != bot.Id {
		return nil
	}
	action := strings.TrimPrefix(q.Data, "ms:")
	if action != "join" && action != "leave" {
		return standoffDetails(bot, ctx, action)
	}
	text := "Набор закрыт."
	standoffLobby.Lock()
	g := standoffLobby.current
	if g != nil && g.chat == m.Chat.Id && g.msg == m.MessageId && time.Now().Before(g.until) && m.EphemeralMessageId == 0 {
		text = g.register(*u, action == "join")
	}
	standoffLobby.Unlock()
	_, err := q.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: text})
	return err
}

func standoffButtons(join bool) gotgbot.InlineKeyboardMarkup {
	a, b := gotgbot.InlineKeyboardButton{Text: "📜 Хроника", CallbackData: "ms:log"}, gotgbot.InlineKeyboardButton{Text: "🔎 Мои результаты", CallbackData: "ms:me"}
	if join {
		a = gotgbot.InlineKeyboardButton{Text: "🔫 Вписаться", CallbackData: "ms:join"}
		b = gotgbot.InlineKeyboardButton{Text: "🏃 Соскочить", CallbackData: "ms:leave"}
	}
	return gotgbot.InlineKeyboardMarkup{InlineKeyboard: [][]gotgbot.InlineKeyboardButton{{a, b}}}
}

func (g *standoffGame) invitation(seconds int) string {
	intro := g.scene.setup
	if seconds <= 45 {
		intro = g.scene.wait
	}
	if seconds <= 15 {
		intro = g.scene.tension
	}
	if len(g.roster) > 1 {
		if seconds <= 30 && seconds > 15 {
			intro = fmt.Sprintf(standoffEntrances[g.entrance], g.roster[len(g.roster)-1].name)
		}
		if seconds <= 5 {
			intro = fmt.Sprintf(standoffCloseups[g.closeup], g.roster[0].name)
		}
	}
	var names []string
	for _, p := range g.roster[:min(len(g.roster), 24)] {
		names = append(names, p.name)
	}
	if len(g.roster) > len(names) {
		names = append(names, fmt.Sprintf("и ещё %d", len(g.roster)-len(names)))
	}
	return fmt.Sprintf("Началась мексиканская дуэль%s\n\n%s\n\n👥 Участники (%d)\n%s\n\n🔫 У каждого по 6 зарядов. Возможны самострелы. От админов всё рикошетит.\n⚠️ За ранения — мьют от 1 до 60 мин.\n⏳ До начала — %d сек.", g.title, intro, len(g.roster), strings.Join(names, ", "), seconds)
}

func (g *standoffGame) edit(bot *gotgbot.Bot, text string, kb gotgbot.InlineKeyboardMarkup) error {
	_, _, err := bot.EditMessageText(&gotgbot.EditMessageTextOpts{ChatId: g.chat, MessageId: g.msg, Text: text, ReplyMarkup: kb, LinkPreviewOptions: &gotgbot.LinkPreviewOptions{IsDisabled: true}})
	if err != nil && strings.Contains(err.Error(), "message is not modified") {
		return nil
	}
	return err
}

func MexicanStandoff(bot *gotgbot.Bot, ctx *ext.Context) error {
	return runStandoff(bot, ctx, rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())), func(t time.Time) { time.Sleep(time.Until(t)) })
}

// The command owns the clock and every edit. Only roster changes happen in
// callbacks, under a short lock. Never hold it while waiting for Telegram.
func runStandoff(bot *gotgbot.Bot, ctx *ext.Context, r *rand.Rand, wait func(time.Time)) error {
	m, u := ctx.Message, ctx.EffectiveUser
	if m == nil || u == nil || u.IsBot || m.SenderChat != nil || m.Chat.Id != Config.Chat || (m.Chat.Type != "supergroup" && m.Chat.Type != "group") {
		return nil
	}
	g := &standoffGame{chat: m.Chat.Id, host: *u, scene: standoffScenes[r.IntN(len(standoffScenes))]}
	g.entrance = r.IntN(len(standoffEntrances))
	g.closeup = r.IntN(len(standoffCloseups))
	if args := ctx.Args(); len(args) > 1 {
		g.title += " «" + standoffText(strings.Join(args[1:], " "), 96) + "»"
	}
	g.title += "\n" + g.scene.place
	g.register(*u, true)
	standoffLobby.Lock()
	if standoffLobby.current != nil {
		standoffLobby.Unlock()
		return Reply("Мексиканская дуэль уже идёт. Дождись итогов.", *ctx)
	}
	standoffLobby.current = g
	standoffLobby.Unlock()
	defer func() { standoffLobby.Lock(); standoffLobby.current = nil; standoffLobby.Unlock() }()
	joinButtons := standoffButtons(true)
	opts := &gotgbot.SendMessageOpts{ReplyMarkup: joinButtons, LinkPreviewOptions: &gotgbot.LinkPreviewOptions{IsDisabled: true}}
	if m.IsTopicMessage {
		opts.MessageThreadId = m.MessageThreadId
	}
	sent, err := bot.SendMessage(g.chat, g.invitation(60), opts)
	if err != nil {
		return err
	}
	start := time.Now()
	standoffLobby.Lock()
	g.msg = sent.MessageId
	g.until = start.Add(time.Minute)
	standoffLobby.Unlock()
	for elapsed := 5; elapsed < 60; elapsed += 5 {
		deadline := start.Add(time.Duration(elapsed) * time.Second)
		if time.Now().After(deadline.Add(4 * time.Second)) {
			continue
		}
		wait(deadline)
		if !time.Now().Before(g.until) {
			break
		}
		standoffLobby.Lock()
		text := g.invitation(60 - elapsed)
		standoffLobby.Unlock()
		if err := g.edit(bot, text, joinButtons); err != nil {
			slog.Warn("standoff countdown edit failed")
		}
	}
	wait(g.until)
	standoffLobby.Lock()
	g.until = time.Time{}
	standoffLobby.Unlock()
	header := "🔫 Мексиканская дуэль" + g.title
	empty := gotgbot.InlineKeyboardMarkup{}
	if len(g.roster) < 2 {
		return g.edit(bot, header+"\n\nНе набралось даже двоих. Сегодня обойдёмся без свидетелей и без мьютов.", empty)
	}
	if err := g.edit(bot, header+"\n\nНабор закрыт. "+g.scene.tension, empty); err != nil {
		return err
	}
	admins, err := bot.GetChatAdministrators(g.chat, nil)
	if err != nil || len(admins) == 0 {
		return g.edit(bot, header+"\n\nНе удалось проверить права участников. Дуэль отменена без мьютов.", empty)
	}
	ids := map[int64]bool{}
	for _, a := range admins {
		ids[a.GetUser().Id] = true
	}
	seen := map[string]int{}
	for i := range g.roster {
		p := &g.roster[i]
		p.admin = ids[p.id]
		seen[p.name]++
		if seen[p.name] > 1 {
			p.name += fmt.Sprintf(" №%d", seen[p.name])
		}
	}
	v := playStandoff(g.roster, r)
	frames, log, personal := v.story(g.scene, g.host.Id, r)
	for i := range frames {
		deadline := start.Add(time.Minute + time.Duration(i+1)*time.Minute/time.Duration(len(frames)+1))
		if i < len(frames)-1 && time.Now().After(deadline.Add(3*time.Second)) {
			continue
		}
		wait(deadline)
		text := header + "\n\n" + strings.Join(frames[:i+1], "\n\n")
		if err := g.edit(bot, text, empty); err != nil {
			if i == len(frames)-1 {
				return err
			}
			slog.Warn("standoff scene edit failed")
		}
	}
	wait(start.Add(2 * time.Minute))
	v.applyMutes(bot, g.chat, &g.host)
	public, archive := v.final(header, frames, log, g.host.Id)
	keyboard := standoffButtons(false)
	saveErr := v.save(g.chat, g.msg, g.host.Id, archive, personal)
	if saveErr != nil {
		keyboard = empty
		public += "\n⚠️ Не удалось сохранить статистику и хронику."
	}
	if err := g.edit(bot, public, keyboard); err != nil {
		wait(time.Now().Add(2 * time.Second))
		if err := g.edit(bot, public, keyboard); err != nil {
			return err
		}
	}
	return saveErr
}

func (v volley) applyMutes(bot *gotgbot.Bot, chat int64, host *gotgbot.User) {
	canReact := true
	for i := range v.players {
		p := &v.players[i]
		minutes := p.penalty()
		if p.admin || minutes == 0 {
			continue
		}
		// Preserve existing restrictions and promotions after the roster freeze.
		member, err := bot.GetChatMember(chat, p.id, nil)
		if err != nil || member == nil || member.GetStatus() != "member" {
			continue
		}
		ok, err := restrictChatMemberTracked(bot, chat, p.id, gotgbot.ChatPermissions{CanReactToMessages: &canReact},
			&gotgbot.RestrictChatMemberOpts{UntilDate: time.Now().Add(time.Duration(minutes) * time.Minute).Unix()}, host, "mexicanstandoff")
		if err == nil && ok {
			p.minutes = minutes
		} else {
			slog.Warn("standoff restriction failed")
		}
	}
}
