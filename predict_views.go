package main

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	tg "github.com/PaulSonOfLars/gotgbot/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type predScreen struct {
	year int
	text string
	keys tg.InlineKeyboardMarkup
}

func screen(year int, format string, args ...any) predScreen {
	return predScreen{year: year, text: fmt.Sprintf(format, args...)}
}
func predButton(title, op string, year int, values ...int) tg.InlineKeyboardButton {
	data := fmt.Sprintf("pd:%s:%d", op, year)
	for _, n := range values {
		data += ":" + strconv.Itoa(n)
	}
	return tg.InlineKeyboardButton{Text: title, CallbackData: data}
}
func (s *predScreen) row(buttons ...tg.InlineKeyboardButton) {
	if len(buttons) > 0 {
		s.keys.InlineKeyboard = append(s.keys.InlineKeyboard, buttons)
	}
}
func (s *predScreen) add(title, op string, values ...int) {
	s.row(predButton(title, op, s.year, values...))
}
func (s *predScreen) pages(op string, start, size, count int, extra ...int) {
	var row []tg.InlineKeyboardButton
	if start > 0 {
		row = append(row, predButton("←", op, s.year, append([]int{start - size}, extra...)...))
	}
	if start+size < count {
		row = append(row, predButton("→", op, s.year, append([]int{start + size}, extra...)...))
	}
	s.row(row...)
}
func (y predictionYear) link(id int64) string {
	if id == 0 {
		return ""
	}
	path := y.Username
	if path == "" {
		chat := fmt.Sprint(y.Chat)
		if !strings.HasPrefix(chat, "-100") || len(chat) <= 4 {
			return ""
		}
		path = "c/" + chat[4:]
	}
	if y.Thread != 0 {
		path += fmt.Sprintf("/%d", y.Thread)
	}
	return fmt.Sprintf("https://t.me/%s/%d", path, id)
}
func (s *predScreen) share(y predictionYear) {
	if link := y.link(y.Invite); link != "" {
		s.row(tg.InlineKeyboardButton{Text: "🔗 Поделиться опросом", Url: "https://t.me/share/url?url=" + url.QueryEscape(link)})
	}
}
func predShort(text string, n int) string {
	r := []rune(strings.Join(strings.Fields(text), " "))
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return string(r)
}
func predInvitation(y predictionYear, n int) predScreen {
	s := screen(y.Year, "🔮 Предсказания Завтракаста %d\n\nПопробуй предсказать главные события года в играх, кино, сериалах и технологиях.\n\n📝 Вопросов — %d\n👥 Участников при обновлении — %d\n📅 Приём прогнозов до %s\n🏆 Итоги — %s\n\nИзменить ответ после выбора нельзя.", y.Year, len(y.Questions), n, predDate(y.CloseAt), predDate(y.PublishAt))
	if y.State == predOpen {
		s.add("🔮 Сделать прогноз", "start")
	} else {
		s.text = fmt.Sprintf("🔮 Предсказания Завтракаста %d\n\nГолосование закрыто. Участников — %d.", y.Year, n)
		if y.State == predPublished {
			s.text += "\nИтоги опубликованы."
		} else {
			s.text += "\n🏆 Итоги — " + predDate(y.PublishAt)
		}
	}
	s.add("📋 Мои прогнозы", "mine")
	s.share(y)
	return s
}
func (s *predScreen) results() {
	s.add("📋 Мои результаты", "mine")
	s.add("📊 Статистика ответов", "stats")
	s.add("🏆 Все участники", "players")
}
func predSummary(y predictionYear, r predReport) predScreen {
	n := len(r.Players)
	s := screen(y.Year, "🔮 Итоги предсказаний Завтракаста %d\n\nУчастников — %d\nЗачтено вопросов — %d\nБез результата — %d · Аннулировано — %d\n", y.Year, n, r.Total, y.unresolved(), r.Annulled)
	if n > 0 && r.Total > 0 {
		for i, p := range r.Players {
			if p.Rank > 3 {
				break
			}
			if i >= 12 {
				s.text += "\nОстальные участники с тем же местом — в рейтинге."
				break
			}
			s.text += fmt.Sprintf("\n%s %s — %d/%d", []string{"", "🥇", "🥈", "🥉"}[p.Rank], p.Name, p.Score, r.Total)
		}
		s.text += fmt.Sprintf("\n\n🎯 В среднем угадали %.1f из %d.", float64(r.Correct)/float64(n), r.Total)
		for k, i := range []int{r.Rare, r.Common} {
			q := y.Questions[i]
			s.text += fmt.Sprintf("\n\n%s\n%s — %s (%.1f%%)", []string{"Самое неожиданное событие", "Самое предсказуемое событие"}[k], q.Text, q.Options[q.Correct-1], 100*float64(r.hits(y, i))/float64(n))
		}
	}
	if y.State == predPublished {
		s.results()
	}
	return s
}
func predDetail(y predictionYear, r predReport, id int64, start int, other bool) predScreen {
	n := len(y.Questions)
	p := r.ByID[id]
	s := screen(y.Year, "🔮 Твои предсказания на %d год", y.Year)
	if p == nil {
		s.text += "\nСохранённых ответов нет."
		return s
	}
	if other {
		s.text = fmt.Sprintf("🔮 %s · %d", p.Name, y.Year)
	}
	published := y.State == predPublished
	if published {
		if r.Total > 0 {
			s.text += fmt.Sprintf("\nВерно — %d/%d (%.1f%%) · Место — %d из %d", p.Score, r.Total, 100*float64(p.Score)/float64(r.Total), p.Rank, len(r.Players))
			rare := -1
			for i, q := range y.Questions {
				if q.Correct > 0 && p.Choices[i] == q.Correct && (rare < 0 || r.hits(y, i) < r.hits(y, rare)) {
					rare = i
				}
			}
			if rare >= 0 {
				s.text += fmt.Sprintf("\nСамый редкий верный прогноз — %s → %s (угадали %d из %d)", y.Questions[rare].Text, y.Questions[rare].Options[p.Choices[rare]-1], r.hits(y, rare), len(r.Players))
			}
		} else {
			s.text += "\nНет зачтённых вопросов."
		}
	} else if n > 0 && p.Choices[n-1] != 0 {
		s.text += fmt.Sprintf("\nВсе прогнозы сохранены (%d/%d)!", n, n)
	}
	for i := start; i < min(start+3, n); i++ {
		q := y.Questions[i]
		choice := "нет ответа"
		if c := p.Choices[i]; c > 0 {
			choice = q.Options[c-1]
		}
		s.text += fmt.Sprintf("\n\n%d. %s — %s", i+1, q.Text, choice)
		if published {
			s.text += "\n" + predVerdict(q, p.Choices[i])
		}
	}
	if other {
		s.pages("person", start, 3, n, int(id))
		s.add("К участникам", "players")
	} else {
		s.pages("mine", start, 3, n)
	}
	return s
}
func predVerdict(q predictionQuestion, choice int) string {
	if q.Correct < 0 {
		return "Аннулирован"
	}
	if q.Correct == 0 {
		return "Без результата"
	}
	mark := "❌ "
	if choice == q.Correct {
		mark = "✅ "
	}
	if choice < 0 {
		mark = ""
	}
	return mark + "Верный ответ — " + q.Options[q.Correct-1]
}

type predAction struct {
	op            string
	year, a, b, c int
	token         int64
}

func predChoose(db *gorm.DB, public bool, offset int) (predScreen, error) {
	var years []predictionYear
	query := db.Where("chat = ? AND state <> ?", Config.Chat, predDraft)
	if public {
		query = query.Where("state = ? AND close_at > ?", predOpen, time.Now().Unix())
	}
	if err := query.Order("year desc").Find(&years).Error; err != nil {
		return predScreen{}, err
	}
	s := screen(0, "Сейчас нет активных опросов")
	if len(years) == 0 {
		return s, nil
	}
	if len(years) == 1 {
		return screen(years[0].Year, ""), nil
	}
	s.text = "🔮 Выбери год"
	op := "start"
	if public {
		op = "invite"
		s.text = "Какой опрос опубликовать?"
	}
	for i := offset; i < min(offset+10, len(years)); i++ {
		y := years[i]
		label := predStates[y.State]
		if y.State == predPublished {
			label = "Архив"
		}
		s.row(predButton(fmt.Sprintf("%d · %s", y.Year, label), op, y.Year))
	}
	if public {
		s.pages("public", offset, 10, len(years))
	} else {
		s.pages("menu", offset, 10, len(years))
	}
	return s, nil
}

func predPersonal(db *gorm.DB, user tg.User, x predAction) (predScreen, error) {
	if x.op == "menu" {
		s, err := predChoose(db, false, x.a)
		if err != nil || s.year == 0 {
			return s, err
		}
		x = predAction{op: "start", year: s.year}
	}
	if x.op == "vote" {
		name := strings.TrimSpace(user.FirstName + " " + user.LastName)
		if user.Username != "" {
			name = "@" + user.Username
		}
		v := predictionVote{Year: x.year, Voter: user.Id, Name: predShort(name, 40), Question: x.a, Choice: x.b}
		if err := predAnswer(db, Config.Chat, v, x.c); err != nil && err != predStale {
			return predScreen{}, err
		}
		x = predAction{op: "next", year: x.year}
	}
	// Prevent test resets and structural edits between the two reads.
	var y predictionYear
	var votes []predictionVote
	err := db.Transaction(func(tx *gorm.DB) error {
		var err error
		y, err = predLoad(tx.Clauses(clause.Locking{Strength: "SHARE"}), x.year, Config.Chat)
		if err != nil || y.State == predDraft || y.InvitePending {
			return err
		}
		id := user.Id
		if y.State == predPublished {
			id = 0
		}
		votes, err = predVotes(tx, y.Year, id)
		return err
	})
	if err != nil {
		return predScreen{}, err
	}
	if y.State == predDraft || y.InvitePending {
		return screen(0, "Сейчас нет активных опросов"), nil
	}
	published := y.State == predPublished
	r := predScore(y, votes)
	n := len(y.Questions)
	var s predScreen
	switch {
	case published && x.op == "players":
		s = screen(y.Year, "🏆 Участники · %d", y.Year)
		for i := x.a; i < min(x.a+8, len(r.Players)); i++ {
			p := r.Players[i]
			s.add(fmt.Sprintf("%d. %s · %d/%d", p.Rank, p.Name, p.Score, r.Total), "person", 0, int(p.ID))
		}
		s.pages("players", x.a, 8, len(r.Players))
	case published && x.op == "stats" && x.a < n:
		q := y.Questions[x.a]
		s = screen(y.Year, "📊 %d/%d · %s\n", x.a+1, n, q.Text)
		missing := len(r.Players)
		for j, o := range q.Options {
			count := r.Counts[x.a][j]
			missing -= count
			s.text += fmt.Sprintf("\n%s — %d", o, count)
		}
		s.text += fmt.Sprintf("\nБез ответа — %d\n%s", missing, predVerdict(q, -1))
		s.pages("stats", x.a, 1, n)
	case published && x.op == "person":
		s = predDetail(y, r, int64(x.b), x.a, true)
	case y.active(time.Now().Unix()) && len(votes) < n && (x.op == "next" || x.op == "start" && len(votes) == 0):
		i := len(votes)
		q := y.Questions[i]
		s = screen(y.Year, "🔮 Предсказания %d · %d/%d\n\n%s", y.Year, i+1, n, q.Text)
		for j, o := range q.Options {
			s.add(o, "vote", i, j+1, y.Revision)
		}
	default:
		if x.op != "mine" {
			x.a = 0
		}
		s = predDetail(y, r, user.Id, x.a, false)
		if y.active(time.Now().Unix()) && len(votes) < n {
			s.add(fmt.Sprintf("Продолжить · %d/%d", len(votes)+1, n), "next")
		}
		if y.State == predClosed || y.State == predOpen && !y.active(time.Now().Unix()) {
			s.text += "\nГолосование закрыто."
		}
		s.share(y)
	}
	if published {
		s.results()
	}
	return s, nil
}
