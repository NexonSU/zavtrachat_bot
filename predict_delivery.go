package main

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	tg "github.com/PaulSonOfLars/gotgbot/v2"
	"gorm.io/gorm"
)

func predReportFor(db *gorm.DB, y predictionYear) (predReport, error) {
	votes, err := predVotes(db, y.Year, 0)
	if err != nil {
		return predReport{}, err
	}
	return predScore(y, votes), nil
}

func predEdit(bot *tg.Bot, chat, id int64, s predScreen) error {
	_, _, err := bot.EditMessageText(&tg.EditMessageTextOpts{ChatId: chat, MessageId: id, Text: s.text, ReplyMarkup: s.keys})
	if err != nil && strings.Contains(err.Error(), "message is not modified") {
		return nil
	}
	return err
}
func predRefresh(bot *tg.Bot, db *gorm.DB, y predictionYear) error {
	if y.Invite == 0 {
		return nil
	}
	r, err := predReportFor(db, y)
	if err != nil {
		return err
	}
	if err = predEdit(bot, y.Chat, y.Invite, predInvitation(y, len(r.Players))); err != nil {
		return err
	}
	return db.Model(&predictionYear{}).Where("year = ? AND invite = ? AND state = ? AND revision = ?", y.Year, y.Invite, y.State, y.Revision).Update("refresh", false).Error
}

// A committed reservation precedes sendMessage. Telegram offers no idempotency
// key. Keep ambiguous sends reserved for reconciliation by the administrator.
func predRejected(err error) bool {
	var api *tg.TelegramError
	return errors.As(err, &api) && api.Code >= 400 && api.Code < 500
}
func predFinish(db *gorm.DB, year int, summary bool, id int64) error {
	return predChange(db, year, Config.Chat, func(tx *gorm.DB, y *predictionYear) error {
		if summary {
			if !y.SummaryPending {
				return predStale
			}
			y.SummaryPending = false
			if id > 0 {
				y.Summary = id
				y.State = predPublished
				y.Refresh = y.Invite != 0
			}
		} else {
			if !y.InvitePending {
				return predStale
			}
			y.InvitePending = false
			if id > 0 {
				if y.ResetPending {
					if err := predReset(tx, y); err != nil {
						return err
					}
				}
				y.Invite = id
				y.Refresh = true
			}
			y.ResetPending = false
		}
		y.PendingSince = 0
		return nil
	})
}

func predPublish(bot *tg.Bot, db *gorm.DB, x predAction, thread int64, username string, now int64) (predScreen, error) {
	summary := x.op == "final" || x.op == "auto"
	var s predScreen
	var target predictionYear
	err := predChange(db, x.year, Config.Chat, func(tx *gorm.DB, y *predictionYear) error {
		if y.SummaryPending || y.InvitePending || y.State == predPublished {
			return predStale
		}
		if x.op != "auto" && x.a != y.Revision {
			return predStale
		}
		r, err := predReportFor(tx, *y)
		if err != nil {
			return err
		}
		if summary {
			if y.State != predClosed || x.op == "auto" && now < y.PublishAt {
				return predStale
			}
			y.SummaryPending = true
			target = *y
			target.State = predPublished
			s = predSummary(target, r)
		} else {
			if !y.active(now) || y.Invite != 0 && x.op != "restore" || y.Invite == 0 && x.op == "restore" {
				return predStale
			}
			if y.Invite == 0 {
				if len(r.Players) > 0 && x.op != "keep" && x.op != "wipe" {
					return predStale
				}
				y.Thread = thread
				y.Username = username
			} else if y.Thread != thread {
				return predStale
			}
			y.InvitePending = true
			y.ResetPending = x.op == "wipe"
			count := len(r.Players)
			if y.ResetPending {
				count = 0
			}
			target = *y
			target.Invite = 0
			s = predInvitation(target, count)
		}
		y.PendingSince = time.Now().Unix()
		return nil
	})
	if err != nil {
		return predScreen{}, err
	}
	msg, err := bot.SendMessage(target.Chat, s.text, &tg.SendMessageOpts{MessageThreadId: target.Thread, ReplyMarkup: s.keys})
	if err != nil {
		if predRejected(err) {
			return predScreen{}, errors.Join(err, predFinish(db, x.year, summary, 0))
		}
		return predScreen{}, err
	}
	if msg == nil || msg.MessageId <= 0 {
		return predScreen{}, errors.New("нет номера публикации")
	}
	if err = predFinish(db, x.year, summary, msg.MessageId); err != nil {
		return predScreen{}, err
	}
	if !summary {
		target.Invite = msg.MessageId
		if err := predRefresh(bot, db, target); err != nil {
			slog.Warn("Обновление приглашения", "error", redactToken(err.Error()))
		}
	}
	return screen(x.year, "Опубликовано. %s", target.link(msg.MessageId)), nil
}

func predPublic(bot *tg.Bot, db *gorm.DB, msg *tg.Message, x predAction) (predScreen, error) {
	if x.op == "public" {
		s, err := predChoose(db, true, x.a)
		if err != nil || s.year == 0 {
			return s, err
		}
		x = predAction{op: "invite", year: s.year}
	}
	y, err := predLoad(db, x.year, Config.Chat)
	if err != nil {
		return predScreen{}, err
	}
	if !y.active(time.Now().Unix()) {
		return screen(x.year, "Сейчас нет активных опросов"), nil
	}
	thread := int64(0)
	if msg.IsTopicMessage {
		thread = msg.MessageThreadId
	}
	if y.Invite != 0 {
		s := screen(x.year, "Приглашение уже опубликовано. %s", y.link(y.Invite))
		if thread != y.Thread {
			return s, nil
		}
		err := predRefresh(bot, db, y)
		if err == nil {
			return s, nil
		}
		if !strings.Contains(strings.ToLower(err.Error()), "message to edit not found") {
			return predScreen{}, err
		}
		if x.op != "restore" {
			s.text = "Приглашение удалено. Восстановить в этой теме?"
			s.add("Восстановить", "restore", y.Revision)
			return s, nil
		}
	} else if x.op == "invite" {
		has, err := predHasVotes(db, y.Year)
		if err != nil {
			return predScreen{}, err
		}
		if has {
			s := screen(y.Year, "Есть тестовые ответы за %d год. Что сделать при публикации?", y.Year)
			s.add("Сохранить ответы и опубликовать", "keep", y.Revision)
			s.add("Сбросить ответы и опубликовать", "wipe", y.Revision)
			return s, nil
		}
		x.a = y.Revision
	}
	return predPublish(bot, db, x, thread, msg.Chat.Username, time.Now().Unix())
}

func predReminder(bot *tg.Bot, db *gorm.DB, year int, expectedOwner, now int64) error {
	// Check Telegram outside the lock and reject a reassignment during the lookup.
	if !canManagePredictions(bot, expectedOwner) {
		return nil
	}
	var owner, due int64
	var s predScreen
	err := predChange(db, year, Config.Chat, func(_ *gorm.DB, y *predictionYear) error {
		if y.State != predClosed || y.SummaryPending || now >= y.PublishAt || y.unresolved() == 0 || y.Owner != expectedOwner {
			return nil
		}
		// Coalesce missed slots into a single private notification after downtime.
		for _, slot := range y.Reminders {
			if slot.Sent == 0 && slot.Due >= y.CloseAt && slot.Due <= now && slot.Due > due {
				due = slot.Due
			}
		}
		if due == 0 {
			return nil
		}
		owner = y.Owner
		for i, slot := range y.Reminders {
			if slot.Sent == 0 && slot.Due >= y.CloseAt && slot.Due <= due {
				y.Reminders[i].Sent = -due
				y.Reminders[i].Recipient = owner
			}
		}
		minutes := (y.PublishAt - now + 59) / 60
		s = screen(year, "🔔 Предсказания Завтракаста %d\n\nДо итогов осталось %d ч %d мин.\nБез результата — %d из %d.", year, minutes/60, minutes%60, y.unresolved(), len(y.Questions))
		s.add("Указать результаты", "resolve")
		s.add("Предпросмотр итогов", "preview")
		return nil
	})
	if err != nil || owner == 0 {
		return err
	}
	_, sendErr := bot.SendMessage(owner, s.text, &tg.SendMessageOpts{ReplyMarkup: s.keys})
	if sendErr != nil && !predRejected(sendErr) {
		return sendErr
	}
	err = predChange(db, year, Config.Chat, func(_ *gorm.DB, y *predictionYear) error {
		for i, slot := range y.Reminders {
			if slot.Sent == -due {
				if sendErr != nil {
					y.Reminders[i].Sent = 0
					y.Reminders[i].Recipient = 0
				} else {
					y.Reminders[i].Sent = now
				}
			}
		}
		return nil
	})
	return errors.Join(sendErr, err)
}
func predTick(bot *tg.Bot, db *gorm.DB, now int64) error {
	var years []predictionYear
	if err := db.Where("chat = ? AND (state IN ? OR refresh = ?) AND invite_pending = ? AND summary_pending = ?", Config.Chat, []int{predOpen, predClosed}, true, false, false).Find(&years).Error; err != nil {
		return err
	}
	var errs []error
	for _, y := range years {
		if y.State == predOpen && now >= y.CloseAt {
			err := predChange(db, y.Year, y.Chat, func(_ *gorm.DB, current *predictionYear) error {
				if current.State != predOpen || current.InvitePending || now < current.CloseAt {
					return predStale
				}
				current.State = predClosed
				current.Revision++
				current.Refresh = current.Invite != 0
				y = *current
				return nil
			})
			if err != nil {
				errs = append(errs, err)
				continue
			}
		}
		if y.Refresh {
			errs = append(errs, predRefresh(bot, db, y))
		}
		if y.State != predClosed {
			continue
		}
		if now >= y.PublishAt {
			_, err := predPublish(bot, db, predAction{op: "auto", year: y.Year}, 0, "", now)
			errs = append(errs, err)
		} else if predReminderDue(y, now) {
			errs = append(errs, predReminder(bot, db, y.Year, y.Owner, now))
		}
	}
	return errors.Join(errs...)
}
func predReminderDue(y predictionYear, now int64) bool {
	if y.unresolved() == 0 || y.Owner <= 0 {
		return false
	}
	for _, slot := range y.Reminders {
		if slot.Sent == 0 && slot.Due >= y.CloseAt && slot.Due <= now {
			return true
		}
	}
	return false
}
func runPredictions(ctx context.Context, bot *tg.Bot, db *gorm.DB) {
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if err := predTick(bot, db.WithContext(ctx), time.Now().Unix()); err != nil {
			slog.Error("Прогнозы", "error", redactToken(err.Error()))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
