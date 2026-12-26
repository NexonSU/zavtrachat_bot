package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tg "github.com/PaulSonOfLars/gotgbot/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func predAdminHome(tx *gorm.DB, start int) (predScreen, error) {
	var years []predictionYear
	if err := tx.Where("chat = ?", Config.Chat).Order("year desc").Find(&years).Error; err != nil {
		return predScreen{}, err
	}
	s := screen(0, "⚙️ Управление прогнозами")
	s.add("➕ Создать год", "new")
	for i := start; i < min(start+10, len(years)); i++ {
		y := years[i]
		s.row(predButton(fmt.Sprintf("%d · %s", y.Year, predStates[y.State]), "year", y.Year))
	}
	s.pages("home", start, 10, len(years))
	return s, nil
}

func predPanel(y predictionYear, r predReport) predScreen {
	invite := "отсутствует"
	if y.Invite != 0 {
		invite = fmt.Sprintf("№ %d %s", y.Invite, y.link(y.Invite))
	}
	n := len(y.Questions)
	s := screen(y.Year, "⚙️ Прогнозы на %d год\n\nСтатус — %s\nВопросов — %d\nНачали — %d\nЗавершили — %d\nОпределено — %d/%d\nОтветственный — %d\nПриглашение — %s\nЗакрытие — %s\nИтоги — %s", y.Year, predStates[y.State], n, len(r.Players), r.Complete, n-y.unresolved(), n, y.Owner, invite, predDate(y.CloseAt), predDate(y.PublishAt))
	if y.SummaryPending || y.InvitePending {
		s.text += "\n\nПубликация ожидает подтверждения Telegram. При сбое проверь чат."
		if time.Now().Unix()-y.PendingSince >= 120 {
			s.add("Сверить публикацию", "reconcile")
		}
	} else {
		if y.privateTest() {
			if len(r.Players) == 0 {
				s.add("➕ Добавить вопрос", "add")
				if n > 0 {
					s.add("📝 Управление вопросами", "manage")
				}
			} else {
				s.add("🔄 Сбросить тестовые ответы", "reset")
			}
			if y.State == predOpen && time.Now().Unix() < y.CloseAt {
				s.add("Деактивировать", "off")
			} else if n > 0 && y.CloseAt > time.Now().Unix() {
				s.add("🟢 Активировать", "on")
			}
		}
		if n > 0 {
			s.add("👁 Предпросмотр опроса", "view")
		}
		if y.State == predClosed {
			s.add("✅ Указать результаты", "resolve")
		}
		if n > 0 {
			s.add("👁 Предпросмотр итогов", "preview")
		}
		if y.State != predPublished {
			s.add("🔔 Напоминания", "alerts")
			s.add("⚙️ Настройки года", "settings")
		} else {
			s.text += "\nИтоги опубликованы. " + y.link(y.Summary)
		}
		if y.State == predClosed {
			s.add("Опубликовать итоги сейчас", "confirmFinal")
		}
	}
	s.add("Назад", "home")
	return s
}

func predQuestionList(y predictionYear, x predAction) predScreen {
	resolve := x.op == "resolve"
	s := screen(y.Year, "📝 Вопросы · %d", y.Year)
	if resolve {
		s.text = fmt.Sprintf("✅ Результаты прогнозов %d\nОпределено — %d/%d", y.Year, len(y.Questions)-y.unresolved(), len(y.Questions))
	}
	var indices []int
	for i, q := range y.Questions {
		if !resolve || x.b == 0 || q.Correct == 0 {
			indices = append(indices, i)
		}
	}
	for j := x.a; j < min(x.a+8, len(indices)); j++ {
		i := indices[j]
		q := y.Questions[i]
		mark, op := "", "edit"
		if resolve {
			mark, op = "⏳ ", "judge"
			if q.Correct > 0 {
				mark = "✅ "
			} else if q.Correct < 0 {
				mark = "🚫 "
			}
		}
		s.add(fmt.Sprintf("%s%d. %s", mark, i+1, predShort(q.Text, 38)), op, i, x.a, x.b)
	}
	s.pages(x.op, x.a, 8, len(indices), x.b)
	if resolve {
		if x.b == 0 {
			s.add("Только нерешённые", "resolve", 0, 1)
		} else {
			s.add("Все вопросы", "resolve")
		}
	}
	s.add("Назад", "year")
	return s
}

func predQuestionView(year int, q predictionQuestion) predScreen {
	s := screen(year, "%s", q.Text)
	if q.Criterion != "" {
		s.text += "\n\nКритерий проверки\n" + q.Criterion
	}
	return s
}
func predWizard(d *predictionDialog, warning string) predScreen {
	s := predQuestionView(d.Year, d.Item)
	switch d.Step {
	case "text":
		s.text = "Введи текст вопроса (до 300 символов)."
		if d.Item.Text != "" {
			s.add("Назад", "review")
		}
	case "type":
		s.text += "\n\nВыбери тип ответов."
		s.add("Да / Нет", "binary")
		s.add("Свои варианты", "custom")
		s.add("Назад", "text")
	case "option":
		for i, o := range d.Item.Options {
			s.text += fmt.Sprintf("\n%d. %s", i+1, o)
		}
		s.text += fmt.Sprintf("\n\nВведи вариант № %d (до 32 символов).", len(d.Item.Options)+1)
		if len(d.Item.Options) >= 2 {
			s.add("Готово", "review")
		}
		if len(d.Item.Options) > 0 {
			s.add("Удалить последний", "undo")
		} else {
			s.add("Назад", "type")
		}
	case "criterion":
		s.text = "Введи критерий проверки (до 400 символов)."
		s.add("Убрать критерий", "clearCriterion")
		s.add("Назад", "review")
	case "review":
		for _, o := range d.Item.Options {
			s.add(o, "review")
		}
		if len(d.Item.Options) >= 2 {
			s.add("Сохранить и добавить следующий", "more")
			s.add("Сохранить и выйти", "save")
		}
		s.add("Изменить текст", "text")
		s.add("Изменить варианты", "type")
		if len(d.Item.Options) > 0 {
			s.add("Удалить последний вариант", "undo")
		}
		s.add("Критерий проверки", "criterion")
	case "owner":
		s.text = "Введи Telegram ID администратора. Бот отправит ему проверочное сообщение."
	case "close", "publish", "reminder":
		s.text = "Введи дату и время по Москве в формате ДД.ММ.ГГГГ ЧЧ:ММ."
	case "reconcile":
		s.text = "Проверь чат. Если публикация есть, введи её номер сообщения. Если точно отсутствует, введи 0 для снятия блокировки и повторной попытки."
	case "new":
		defaults := newPredictionYear(d.Year, 0, 0)
		s.text = fmt.Sprintf("Введи год или выбери предложенный.\nЗакрытие — %s\nИтоги — %s", predDate(defaults.CloseAt), predDate(defaults.PublishAt))
		s.add(fmt.Sprintf("Создать %d год", d.Year), "create")
		s.add("Отмена", "home")
		if warning != "" {
			s.text = warning + "\n\n" + s.text
		}
		return s
	}
	s.add("Отмена", "year")
	if warning != "" {
		s.text = warning + "\n\n" + s.text
	}
	return s
}

func predValidOption(options []string, value string) bool {
	if value == "" || utf8.RuneCountInString(value) > 32 || strings.ContainsAny(value, "\r\n") {
		return false
	}
	for _, o := range options {
		if strings.EqualFold(o, value) {
			return false
		}
	}
	return true
}
func predWizardAction(d *predictionDialog, x predAction, input string) predScreen {
	q := &d.Item
	switch x.op {
	case "input":
		switch d.Step {
		case "text":
			if input == "" || utf8.RuneCountInString(input) > 300 {
				return predWizard(d, "Проверь длину вопроса.")
			}
			q.Text = input
			d.Step = "type"
			if len(q.Options) >= 2 {
				d.Step = "review"
			}
		case "option":
			if len(q.Options) >= 5 || !predValidOption(q.Options, input) {
				return predWizard(d, "Нужен новый непустой вариант в одну строку.")
			}
			q.Options = append(q.Options, input)
			if len(q.Options) == 5 {
				d.Step = "review"
			}
		case "criterion":
			if input == "" || utf8.RuneCountInString(input) > 400 {
				return predWizard(d, "Проверь длину критерия.")
			}
			q.Criterion = input
			d.Step = "review"
		}
	case "binary":
		q.Options = []string{"Да", "Нет"}
		d.Step = "review"
	case "custom":
		q.Options = nil
		d.Step = "option"
	case "undo":
		if len(q.Options) > 0 {
			q.Options = q.Options[:len(q.Options)-1]
		}
		d.Step = "option"
	case "clearCriterion":
		q.Criterion = ""
		d.Step = "review"
	default:
		d.Step = x.op
	}
	return predWizard(d, "")
}

func canManagePredictions(bot *tg.Bot, id int64) bool {
	return id > 0 && (IsAdmin(id) || id == Config.SysAdmin || isTelegramChatAdmin(bot, id))
}

var predInputSteps = []string{"new", "text", "option", "criterion", "owner", "close", "publish", "reminder", "reconcile"}

func predSetting(bot *tg.Bot, y *predictionYear, d *predictionDialog, input string) string {
	if d.Step == "owner" {
		id, err := strconv.ParseInt(input, 10, 64)
		if err != nil || !canManagePredictions(bot, id) {
			return "Нужен ID администратора прогнозов."
		}
		if _, err = bot.SendMessage(id, fmt.Sprintf("Проверка личных сообщений для прогнозов на %d год.", y.Year), nil); err != nil {
			return "Не удалось написать администратору. Попроси его открыть диалог с ботом."
		}
		y.Owner = id
	} else {
		t, err := time.ParseInLocation(predLayout, input, predZone)
		if err != nil || t.Unix() <= time.Now().Unix() {
			return "Нужна корректная дата в будущем."
		}
		at := t.Unix()
		switch d.Step {
		case "close":
			if y.State >= predClosed || at >= y.PublishAt || y.State == predOpen && time.Now().Unix() >= y.CloseAt {
				return "Приём должен закончиться до итогов. Закрытое голосование открыть нельзя."
			}
			y.CloseAt = at
		case "publish":
			if at <= y.CloseAt {
				return "Итоги должны быть позже закрытия."
			}
			y.PublishAt = at
		case "reminder":
			if at < y.CloseAt || at >= y.PublishAt {
				return "Напоминание должно быть между закрытием и итогами."
			}
			for _, r := range y.Reminders {
				if r.Due == at {
					return "Это время уже выбрано."
				}
			}
			y.Reminders = append(y.Reminders, predictionReminder{Due: at})
		}
	}
	y.Refresh = y.Invite != 0
	return ""
}

// The persisted dialog is also a single-use list of allowed actions. Buttons
// from older screens can't perform a second mutation or target a new question.
func predAdmin(bot *tg.Bot, db *gorm.DB, id, message int64, x predAction, raw, input string) (predScreen, bool, error) {
	if !canManagePredictions(bot, id) {
		return screen(0, "У тебя нет прав для управления прогнозами."), true, nil
	}
	var s predScreen
	handled := true
	var after func() (predScreen, error)
	err := db.Transaction(func(tx *gorm.DB) error {
		d := predictionDialog{Admin: id}
		if x.op != "input" {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&d).Error; err != nil {
				return err
			}
		}
		result := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("admin = ?", id).Find(&d)
		if result.Error != nil {
			return result.Error
		}
		if x.op == "input" {
			if result.RowsAffected == 0 || !slices.Contains(predInputSteps, d.Step) {
				handled = false
				return nil
			}
			if message <= d.LastMessage {
				return nil
			}
			x.year = d.Year
		} else if raw != "" {
			shortcut := x.token == 0 && (x.op == "resolve" || x.op == "preview")
			if !shortcut && (!slices.Contains(d.Allowed, raw) || x.token != d.Token) {
				return predStale
			}
		} else if message > 0 && message <= d.LastMessage {
			return nil
		}
		d.LastMessage = max(d.LastMessage, message)
		input = strings.TrimSpace(input)
		var err error
		switch {
		case x.op == "home":
			d.Step = ""
			s, err = predAdminHome(tx, x.a)
		case x.op == "new":
			d.Year = time.Now().In(predZone).Year() + 1
			d.Step = "new"
			d.Item = predictionQuestion{}
			s = predWizard(&d, "")
		case x.op == "create" || x.op == "input" && d.Step == "new":
			year := d.Year
			if x.op == "input" {
				year, _ = strconv.Atoi(input)
			}
			if year < 2000 || year > 9999 {
				s = predWizard(&d, "Введи четырёхзначный год.")
				break
			}
			y := newPredictionYear(year, id, Config.Chat)
			res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&y)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				s = predWizard(&d, "")
				s.text = "Такой год уже есть.\n" + s.text
				break
			}
			d.Step = ""
			d.Year = year
			d.Revision = y.Revision
			s = predPanel(y, predReport{})
		case x.op == "final":
			d.Step = ""
			after = func() (predScreen, error) { return predPublish(bot, db, x, 0, "", time.Now().Unix()) }
		case x.op == "input" && d.Step == "reconcile":
			mid, e := strconv.ParseInt(input, 10, 64)
			if e != nil || mid < 0 {
				s = predWizard(&d, "Нужен номер сообщения.")
				break
			}
			y, e := predLoad(tx, x.year, Config.Chat)
			if e != nil {
				return e
			}
			if y.PendingSince == 0 || time.Now().Unix()-y.PendingSince < 120 || y.Revision != d.Revision {
				return predStale
			}
			if e = predFinish(tx, x.year, y.SummaryPending, mid); e != nil {
				return e
			}
			d.Step = ""
			s, err = predAdminHome(tx, 0)
		default:
			err = predChange(tx, x.year, Config.Chat, func(t *gorm.DB, y *predictionYear) error {
				if x.op != "year" && x.op != "resolve" && x.op != "preview" && (d.Year != y.Year || d.Revision != y.Revision) {
					return predStale
				}
				d.Year = y.Year
				r, e := predReportFor(t, *y)
				if e != nil {
					return e
				}
				s, e = predAdminYear(bot, t, y, r, &d, x, input)
				d.Revision = y.Revision
				return e
			})
		}
		if err != nil {
			return err
		}
		d.Token++
		d.Allowed = nil
		for _, row := range s.keys.InlineKeyboard {
			for j := range row {
				row[j].CallbackData += "@" + strconv.FormatInt(d.Token, 10)
				d.Allowed = append(d.Allowed, row[j].CallbackData)
			}
		}
		return tx.Select("*").Updates(&d).Error
	})
	if err == nil && after != nil {
		s, err = after()
	}
	return s, handled, err
}

func predAdminYear(bot *tg.Bot, tx *gorm.DB, y *predictionYear, r predReport, d *predictionDialog, x predAction, input string) (predScreen, error) {
	n := len(y.Questions)
	editable := y.privateTest() && len(r.Players) == 0
	pending := y.InvitePending || y.SummaryPending
	stale := func() (predScreen, error) { return predScreen{}, predStale }
	if pending && x.op != "year" && x.op != "reconcile" {
		return stale()
	}
	if y.State == predPublished && !slices.Contains([]string{"year", "view", "preview"}, x.op) {
		return stale()
	}
	if x.op != "input" && x.op != "save" && x.op != "more" {
		d.Step = ""
	}
	s := screen(y.Year, "")
	switch x.op {
	case "year":
		return predPanel(*y, r), nil
	case "on", "off":
		if !y.privateTest() || n == 0 || x.op == "on" && (y.State != predDraft || y.CloseAt <= time.Now().Unix()) || x.op == "off" && (y.State != predOpen || y.CloseAt <= time.Now().Unix()) {
			return stale()
		}
		y.State = predOpen
		if x.op == "off" {
			y.State = predDraft
		}
	case "reset":
		if !y.privateTest() {
			return stale()
		}
		s.text = "Удалить все тестовые ответы за этот год? Восстановить их будет нельзя."
		s.add("Да, сбросить", "resetYes")
	case "resetYes":
		if err := predReset(tx, y); err != nil {
			return predScreen{}, err
		}
		return predPanel(*y, predReport{}), nil
	case "settings":
		s.text = fmt.Sprintf("Закрытие — %s\nИтоги — %s\nОтветственный — %d", predDate(y.CloseAt), predDate(y.PublishAt), y.Owner)
		if y.State < predClosed {
			s.add("Изменить закрытие", "close")
		}
		s.add("Изменить дату итогов", "publish")
		s.add("Назначить ответственного", "owner")
	case "alerts":
		s.text = "🔔 Напоминания ответственному администратору"
		for i, slot := range y.Reminders {
			if slot.Sent == 0 {
				s.add("Удалить · "+predDate(slot.Due), "drop", i)
			} else {
				status := "отправлено"
				if slot.Sent < 0 {
					status = "доставка не подтверждена"
				}
				s.text += fmt.Sprintf("\n%s · %s · %d", predDate(slot.Due), status, slot.Recipient)
			}
		}
		if len(y.Reminders) < 32 {
			s.add("Добавить время", "reminder")
		}
	case "drop":
		if x.a >= len(y.Reminders) || y.Reminders[x.a].Sent != 0 {
			return stale()
		}
		y.Reminders = slices.Delete(y.Reminders, x.a, x.a+1)
	case "close", "publish", "owner", "reminder", "reconcile":
		if x.op == "reconcile" && !pending {
			return stale()
		}
		d.Step = x.op
		return predWizard(d, ""), nil
	case "preview":
		s = predSummary(*y, r)
		s.keys = tg.InlineKeyboardMarkup{}
		s.text = "Предпросмотр\n\n" + s.text
	case "confirmFinal":
		if y.State != predClosed {
			return stale()
		}
		s.text = fmt.Sprintf("Опубликовать итоги в общем чате и зафиксировать ответы? Без результата — %d. Повторной автоматической публикации не будет.", y.unresolved())
		s.add("Да, опубликовать", "final", y.Revision)
	case "resolve", "manage":
		if x.op == "resolve" && y.State != predClosed || x.op == "manage" && !editable {
			return stale()
		}
		return predQuestionList(*y, x), nil
	case "edit", "view", "judge":
		if x.a >= n {
			return stale()
		}
		q := y.Questions[x.a]
		s = predQuestionView(y.Year, q)
		s.text = fmt.Sprintf("%d/%d · %s", x.a+1, n, s.text)
		switch x.op {
		case "judge":
			if y.State != predClosed {
				return stale()
			}
			s.text += "\n\n" + predVerdict(q, -1) + "\nВыбери правильный ответ."
			for j, o := range q.Options {
				s.add(o, "correct", x.a, j+1)
			}
			s.add("Аннулировать вопрос", "annul", x.a)
			if q.Correct != 0 {
				s.add("Снять результат", "clear", x.a)
			}
			s.add("Назад", "resolve", x.b, x.c)
			return s, nil
		case "edit":
			if !editable {
				return stale()
			}
			for _, o := range q.Options {
				s.text += "\n• " + o
			}
			s.add("Изменить", "change", x.a)
			if x.a > 0 {
				s.add("↑ Выше", "move", x.a, x.a-1)
			}
			if x.a+1 < n {
				s.add("↓ Ниже", "move", x.a, x.a+1)
			}
			s.add("Удалить вопрос", "remove", x.a)
			s.add("Назад", "manage", x.b)
			return s, nil
		case "view":
			for _, o := range q.Options {
				s.add(o, "view", x.a)
			}
			s.pages("view", x.a, 1, n)
		}
	case "correct", "annul", "clear":
		if y.State != predClosed || x.a >= n || x.b > len(y.Questions[x.a].Options) {
			return stale()
		}
		choice := x.b
		if x.op == "annul" {
			choice = -1
		}
		y.Questions[x.a].Correct = choice
		y.Revision++
		return predQuestionList(*y, predAction{op: "resolve", a: x.a / 8 * 8}), nil
	case "move", "remove", "delete":
		if !editable || x.a >= n || x.b >= n {
			return stale()
		}
		if x.op == "remove" {
			s.text = "Удалить вопрос «" + y.Questions[x.a].Text + "»?"
			s.add("Да, удалить", "delete", x.a)
			break
		}
		if x.op == "move" {
			y.Questions[x.a], y.Questions[x.b] = y.Questions[x.b], y.Questions[x.a]
		} else {
			y.Questions = slices.Delete(y.Questions, x.a, x.a+1)
			if n == 1 {
				y.State = predDraft
			}
		}
		y.Revision++
		return predPanel(*y, r), nil
	case "add", "change":
		if !editable {
			return stale()
		}
		d.Index = n
		d.Step = "text"
		d.Item = predictionQuestion{}
		if x.op == "change" {
			if x.a >= n {
				return stale()
			}
			d.Index = x.a
			d.Item = y.Questions[x.a]
			d.Step = "review"
		}
		return predWizard(d, ""), nil
	case "save", "more":
		if !editable || d.Step != "review" || d.Item.Text == "" || len(d.Item.Options) < 2 || len(d.Item.Options) > 5 || d.Index > n {
			return stale()
		}
		if d.Index == n {
			y.Questions = append(y.Questions, d.Item)
		} else {
			y.Questions[d.Index] = d.Item
		}
		d.Step = ""
		if x.op == "more" {
			y.Revision++
			d.Index = len(y.Questions)
			d.Step = "text"
			d.Item = predictionQuestion{}
			return predWizard(d, ""), nil
		}
	case "input":
		if slices.Contains([]string{"close", "publish", "owner", "reminder"}, d.Step) {
			if warning := predSetting(bot, y, d, input); warning != "" {
				return predWizard(d, warning), nil
			}
			d.Step = ""
		} else {
			if !editable {
				return stale()
			}
			return predWizardAction(d, x, input), nil
		}
	case "type", "binary", "custom", "undo", "review", "criterion", "text", "clearCriterion":
		if !editable {
			return stale()
		}
		return predWizardAction(d, x, input), nil
	default:
		return stale()
	}
	if s.text != "" {
		s.add("Назад", "year")
		return s, nil
	}
	y.Revision++
	return predPanel(*y, r), nil
}
