package main

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	tg "github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func predTest(t *testing.T) (*tg.Bot, *fakeBotClient) {
	t.Helper()
	bot, c := setupTestEnv(t)
	c.setResult("editEphemeralMessageText", []byte("true"))
	c.setResult("editMessageText", []byte("true"))
	c.setResult("getMyCommands", []byte(`[{"command":"predict","is_ephemeral":true}]`))
	return bot, c
}
func predFixture(t *testing.T, db *gorm.DB, year int) predictionYear {
	t.Helper()
	y := newPredictionYear(year, 100, Config.Chat)
	y.State = predOpen
	y.CloseAt = time.Now().Unix() + 120
	y.PublishAt = y.CloseAt + 120
	y.Reminders = []predictionReminder{{Due: y.CloseAt + 10}}
	for _, title := range []string{"Игры", "Кино", "Техника"} {
		y.Questions = append(y.Questions, predictionQuestion{Text: title, Options: []string{"Да", "Нет"}})
	}
	if err := db.Create(&y).Error; err != nil {
		t.Fatal(err)
	}
	return y
}
func predCheck(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func predClick(t *testing.T, bot *tg.Bot, id, receiver int64, data string) {
	t.Helper()
	msg := testMessage("", &tg.User{Id: bot.Id, IsBot: true})
	if receiver != 0 {
		msg.ReceiverUser = testUser(receiver)
		msg.EphemeralMessageId = 999
		msg.MessageId = 0
	}
	cb := &tg.CallbackQuery{Id: "query", From: *testUser(id), Message: *msg, Data: data}
	predCheck(t, predictCallback(bot, ext.NewContext(bot, &tg.Update{CallbackQuery: cb}, nil)))
}

func TestPredictionPrivacy(t *testing.T) {
	bot, c := predTest(t)
	Config.AntiSpamCount = 0
	dispatcher := newBotDispatcher()
	registerBotHandlers(dispatcher)
	ctx := testContext(bot, "/predict@testbot", testUser(42))
	ctx.Message.MessageId = 0
	ctx.Message.EphemeralMessageId = 77
	processTestUpdate(t, dispatcher, bot, ctx.Update)
	calls := c.callsFor("sendMessage")
	if len(calls) != 1 || calls[0].Params["text"] != "Сейчас нет активных опросов" || calls[0].Params["ephemeral_message_parameters"].(*tg.EphemeralMessageParameters).ReceiverUserId != 42 {
		t.Fatal(calls)
	}
	c.clearCalls()
	predCheck(t, predictPublicCommand(bot, ctx))
	predCheck(t, predictAdminCommand(bot, ctx))
	predClick(t, bot, 42, 42, "pd:keep:2027:1")
	predClick(t, bot, 42, 0, "pd:vote:2027:0:1:1")
	if len(c.sentTexts()) != 0 {
		t.Fatal("unauthorized group output")
	}
	predFixture(t, &DB, 2027)
	predClick(t, bot, 42, 0, "pd:start:2027")
	calls = c.callsFor("sendMessage")
	if len(calls) != 1 {
		t.Fatal(calls)
	}
	params := calls[0].Params["ephemeral_message_parameters"].(*tg.EphemeralMessageParameters)
	if params.ReceiverUserId != 42 || !params.ReplaceCallbackQueryMessage || params.CallbackQueryId != "query" {
		t.Fatal(params)
	}
	predClick(t, bot, 43, 42, "pd:vote:2027:0:1:1")
	predClick(t, bot, 42, 42, "pd:vote:2027:0:1:1")
	predClick(t, bot, 42, 42, "pd:vote:2027:0:2:1")
	edits := c.callsFor("editEphemeralMessageText")
	if len(c.sentTexts()) != 1 || len(c.callsFor("editMessageText")) != 0 || len(edits) != 2 || !strings.Contains(edits[0].Params["text"].(string), "2/3") {
		t.Fatal(c.Calls)
	}
	votes, err := predVotes(&DB, 2027, 0)
	predCheck(t, err)
	if len(votes) != 1 || votes[0].Choice != 1 || votes[0].Voter != 42 {
		t.Fatal(votes)
	}
}

func TestPredictionWizard(t *testing.T) {
	bot, c := predTest(t)
	var s predScreen
	var msg int64
	step := func(op, input string) {
		t.Helper()
		x := predAction{op: op}
		raw := ""
		if op != "home" && op != "input" {
			for _, row := range s.keys.InlineKeyboard {
				for _, button := range row {
					if len(button.CallbackData) > 64 {
						t.Fatal(button)
					}
					a, ok := parsePrediction(button.CallbackData)
					if ok && a.op == op {
						raw = button.CallbackData
						x = a
						break
					}
				}
			}
			if raw == "" {
				t.Fatalf("missing %s on %+v", op, s)
			}
		}
		msg++
		var err error
		s, _, err = predAdmin(bot, &DB, 100, msg, x, raw, input)
		predCheck(t, err)
	}
	step("home", "")
	step("new", "")
	step("input", "2099")
	step("add", "")
	step("input", "Вопрос")
	step("custom", "")
	step("input", "0")
	step("input", " 0 ")
	if !strings.Contains(s.text, "непустой") {
		t.Fatal(s)
	}
	for i := 1; i < 5; i++ {
		step("input", fmt.Sprint(i))
	}
	step("criterion", "")
	step("input", "Проверить по отчёту")
	step("more", "")
	step("input", "Ещё один")
	step("binary", "")
	step("save", "")
	step("manage", "")
	step("edit", "")
	step("move", "")
	step("on", "")
	if len(c.sentTexts()) != 0 {
		t.Fatal("activation must be silent")
	}
	y, err := predLoad(&DB, 2099, Config.Chat)
	predCheck(t, err)
	if len(y.Questions) != 2 || y.Questions[1].Criterion == "" || len(y.Questions[1].Options) != 5 || y.State != predOpen {
		t.Fatal(y)
	}
	v := predictionVote{Year: y.Year, Voter: 42, Question: 0, Choice: 1}
	predCheck(t, predAnswer(&DB, y.Chat, v, y.Revision))
	step("home", "")
	step("year", "")
	if strings.Contains(fmt.Sprint(s.keys), "Добавить вопрос") {
		t.Fatal("edit with votes")
	}
	step("reset", "")
	if ok, _ := predHasVotes(&DB, y.Year); !ok {
		t.Fatal("unconfirmed reset")
	}
	step("resetYes", "")
	if ok, _ := predHasVotes(&DB, y.Year); ok {
		t.Fatal("reset failed")
	}
	if !errors.Is(predAnswer(&DB, y.Chat, v, y.Revision), predStale) {
		t.Fatal("old keyboard after reset")
	}
}

func TestPredictionDelivery(t *testing.T) {
	bot, c := predTest(t)
	y := predFixture(t, &DB, 2027)
	v := predictionVote{Year: y.Year, Voter: 42, Choice: 1, Name: "Аня"}
	predCheck(t, predAnswer(&DB, y.Chat, v, 1))
	msg := testMessage("", testUser(100))
	msg.Chat.Username = "example"
	msg.IsTopicMessage = true
	msg.MessageThreadId = 17
	s, err := predPublic(bot, &DB, msg, predAction{op: "public"})
	predCheck(t, err)
	if !strings.Contains(s.text, "тестовые") || len(c.sentTexts()) != 0 {
		t.Fatal(s)
	}
	_, err = predPublic(bot, &DB, msg, predAction{op: "keep", year: 2027, a: 1})
	predCheck(t, err)
	s, err = predPublic(bot, &DB, msg, predAction{op: "public"})
	predCheck(t, err)
	if len(c.sentTexts()) != 1 || !strings.Contains(s.text, "https://t.me/example/17/555") {
		t.Fatal(s, c.Calls)
	}
	if !errors.Is(predChange(&DB, y.Year, y.Chat, predReset), predStale) {
		t.Fatal("reset after publication")
	}
	predCheck(t, predTick(bot, &DB, y.CloseAt))
	predCheck(t, predTick(bot, &DB, y.CloseAt+11))
	predCheck(t, predTick(bot, &DB, y.CloseAt+12))
	calls := c.callsFor("sendMessage")
	if len(calls) != 2 || calls[1].Params["chat_id"] != int64(100) {
		t.Fatal(calls)
	}
	v.Question = 1
	if !errors.Is(predAnswer(&DB, y.Chat, v, 1), predStale) {
		t.Fatal("late vote")
	}
	predCheck(t, predChange(&DB, y.Year, y.Chat, func(_ *gorm.DB, y *predictionYear) error {
		y.Questions[0].Correct = 1
		y.Questions[1].Correct = -1
		return nil
	}))
	s, err = predPersonal(&DB, *testUser(42), predAction{op: "stats", year: y.Year})
	predCheck(t, err)
	if strings.Contains(s.text, "Верный") {
		t.Fatal(s)
	}
	predCheck(t, predTick(bot, &DB, y.PublishAt+1))
	predCheck(t, migratePredictions(&DB))
	predCheck(t, predTick(bot, &DB, y.PublishAt+2))
	if len(c.sentTexts()) != 3 || !strings.Contains(c.sentTexts()[2], "Аня — 1/1") {
		t.Fatal(c.sentTexts())
	}
	s, err = predPersonal(&DB, *testUser(42), predAction{op: "mine", year: y.Year})
	predCheck(t, err)
	if !strings.Contains(s.text, "100.0%") || !strings.Contains(s.text, "Аннулирован") {
		t.Fatal(s)
	}
}
func TestPredictionAmbiguousDelivery(t *testing.T) {
	bot, c := predTest(t)
	y := predFixture(t, &DB, 2028)
	c.setError("sendMessage", errors.New("timeout"))
	if predTick(bot, &DB, y.PublishAt) == nil {
		t.Fatal("missing error")
	}
	c.setError("sendMessage", nil)
	predCheck(t, predTick(bot, &DB, y.PublishAt+1))
	if len(c.callsFor("sendMessage")) != 1 {
		t.Fatal("duplicate send")
	}
	predCheck(t, predFinish(&DB, y.Year, true, 123))
	predCheck(t, predTick(bot, &DB, y.PublishAt+2))
	stored, err := predLoad(&DB, y.Year, y.Chat)
	predCheck(t, err)
	if stored.State != predPublished || stored.Summary != 123 {
		t.Fatal(stored)
	}
}
func TestPredictionConcurrentVotes(t *testing.T) {
	predTest(t)
	pool, _ := DB.DB()
	pool.SetMaxOpenConns(1)
	predConcurrent(t, &DB)
}
func TestPredictionPostgres(t *testing.T) {
	dsn := isolatedPostgresDSN(t)
	predTest(t)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	predCheck(t, err)
	pool, _ := db.DB()
	defer pool.Close()
	predCheck(t, migratePredictions(db))
	predConcurrent(t, db)
	bot, c := Bot, Bot.BotClient.(*fakeBotClient)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			_, err := predPublish(bot, db, predAction{op: "keep", year: 2027, a: 1}, 0, "", time.Now().Unix())
			if err != nil && !errors.Is(err, predStale) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if len(c.sentTexts()) != 1 {
		t.Fatal("concurrent invitation", c.sentTexts())
	}
	y, err := predLoad(db, 2027, Config.Chat)
	predCheck(t, err)
	for range 4 {
		wg.Go(func() {
			if err := predTick(bot, db, y.PublishAt+1); err != nil && !errors.Is(err, predStale) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if len(c.sentTexts()) != 2 {
		t.Fatal("concurrent results", c.sentTexts())
	}
	_, _, err = predAdmin(bot, db, 100, 100, predAction{op: "home"}, "", "")
	predCheck(t, err)
	s, err := predPersonal(db, *testUser(1), predAction{op: "mine", year: 2027})
	predCheck(t, err)
	if !strings.Contains(s.text, "Нет зачтённых вопросов") {
		t.Fatal(s)
	}
}
func predConcurrent(t *testing.T, db *gorm.DB) {
	y := predFixture(t, db, 2027)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Go(func() {
			v := predictionVote{Year: y.Year, Voter: int64(1 + i%2), Choice: 1 + i/2%2}
			if err := predAnswer(db, y.Chat, v, 1); err != nil && !errors.Is(err, predStale) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	votes, err := predVotes(db, y.Year, 0)
	predCheck(t, err)
	if len(votes) != 2 || votes[0].Voter == votes[1].Voter {
		t.Fatal(votes)
	}
	if db.Create(&votes[0]).Error == nil {
		t.Fatal("composite key missing")
	}
}

func TestPredictionDefaultsAndLimits(t *testing.T) {
	y := newPredictionYear(2027, 100, -1001234567)
	if predDate(y.CloseAt) != "01.01.2027 00:00 МСК" || predDate(y.PublishAt) != "30.12.2027 12:00 МСК" || len(y.Reminders) != 4 || predDate(y.Reminders[3].Due) != "30.12.2027 10:00 МСК" {
		t.Fatal(y)
	}
	y.Thread = 15
	if y.link(77) != "https://t.me/c/1234567/15/77" {
		t.Fatal(y.link(77))
	}
	for _, value := range []string{"", "дА", "первая\nвторая", strings.Repeat("ё", 33)} {
		if predValidOption([]string{"Да"}, value) {
			t.Fatalf("invalid option %q", value)
		}
	}
	for _, raw := range []string{"pd:vote:2027:-1:2:1", "pd:mine:2027:9999999999999999999999", "pd:x", "pd:stats:2027:-3", "pd:reset:2027@x"} {
		if _, ok := parsePrediction(raw); ok {
			t.Fatal(raw)
		}
	}
	group, private, admin := commandMenus(commandListConfig())
	for i, commands := range [][]tg.BotCommand{group, private, admin} {
		found := false
		for _, cmd := range commands {
			if cmd.Command == "predict" {
				found = cmd.IsEphemeral
			}
			if cmd.Command == "predict_admin" || cmd.Command == "predict_public" && (i != 2 || !cmd.IsEphemeral) {
				t.Fatal(cmd)
			}
		}
		if found != (i != 1) {
			t.Fatal("wrong personal command scope")
		}
	}
}

func TestPredictionResumeAndArchive(t *testing.T) {
	bot, c := predTest(t)
	y := predFixture(t, &DB, 2027)
	v := predictionVote{Year: y.Year, Voter: 42, Name: "Аня", Choice: 1}
	predCheck(t, predAnswer(&DB, y.Chat, v, 1))
	predCheck(t, migratePredictions(&DB))
	s, err := predPersonal(&DB, *testUser(42), predAction{op: "menu"})
	predCheck(t, err)
	if !strings.Contains(fmt.Sprint(s.keys), "Продолжить · 2/3") {
		t.Fatal(s)
	}
	for i := 1; i < 3; i++ {
		s, err = predPersonal(&DB, *testUser(42), predAction{op: "vote", year: y.Year, a: i, b: 1, c: 1})
		predCheck(t, err)
	}
	if !strings.Contains(s.text, "3/3") {
		t.Fatal(s)
	}
	s, err = predPersonal(&DB, *testUser(42), predAction{op: "menu"})
	predCheck(t, err)
	if !strings.Contains(s.text, "Все прогнозы сохранены") {
		t.Fatal(s)
	}
	v.Voter = 43
	v.Name = "Борис"
	predCheck(t, predAnswer(&DB, y.Chat, v, 1))
	v.Voter = 44
	v.Name = "Вера"
	v.Choice = 2
	predCheck(t, predAnswer(&DB, y.Chat, v, 1))
	predCheck(t, predTick(bot, &DB, y.CloseAt))
	predCheck(t, predChange(&DB, y.Year, y.Chat, func(tx *gorm.DB, y *predictionYear) error {
		for _, op := range []predAction{{op: "correct", b: 2}, {op: "clear"}, {op: "correct", b: 1}, {op: "annul", a: 1}} {
			if _, err := predAdminYear(bot, tx, y, predReport{}, &predictionDialog{}, op, ""); err != nil {
				return err
			}
		}
		return nil
	}))
	y, err = predLoad(&DB, y.Year, y.Chat)
	predCheck(t, err)
	r, err := predReportFor(&DB, y)
	predCheck(t, err)
	if r.Total != 1 || r.Correct != 2 || r.Annulled != 1 || r.Complete != 1 || r.ByID[42].Rank != 1 || r.ByID[43].Rank != 1 || r.ByID[44].Rank != 3 {
		t.Fatal(r)
	}
	_, err = predPublish(bot, &DB, predAction{op: "final", year: y.Year, a: y.Revision}, 0, "", y.CloseAt+1)
	predCheck(t, err)
	predCheck(t, predTick(bot, &DB, y.PublishAt+5))
	if len(c.sentTexts()) != 1 {
		t.Fatal(c.sentTexts())
	}
	predFixture(t, &DB, 2028)
	s, err = predPersonal(&DB, *testUser(42), predAction{op: "menu"})
	predCheck(t, err)
	if len(s.keys.InlineKeyboard) != 2 {
		t.Fatal(s)
	}
	s, err = predPersonal(&DB, *testUser(42), predAction{op: "person", year: 2027, b: 43})
	predCheck(t, err)
	if !strings.Contains(s.text, "Борис") || !strings.Contains(s.text, "нет ответа") {
		t.Fatal(s)
	}
	s, err = predPersonal(&DB, *testUser(42), predAction{op: "stats", year: 2027})
	predCheck(t, err)
	if !strings.Contains(s.text, "Да — 2") {
		t.Fatal(s)
	}
}

func TestPredictionWipeAndRestore(t *testing.T) {
	bot, c := predTest(t)
	y := predFixture(t, &DB, 2027)
	predCheck(t, predAnswer(&DB, y.Chat, predictionVote{Year: y.Year, Voter: 42, Choice: 2}, 1))
	msg := testMessage("", testUser(100))
	action := predAction{op: "wipe", year: y.Year, a: 1}
	c.setError("sendMessage", &tg.TelegramError{Code: 403, Description: "Forbidden"})
	_, err := predPublic(bot, &DB, msg, action)
	if err == nil {
		t.Fatal("expected rejection")
	}
	if ok, _ := predHasVotes(&DB, y.Year); !ok {
		t.Fatal("votes lost on failed send")
	}
	c.setError("sendMessage", nil)
	_, err = predPublic(bot, &DB, msg, action)
	predCheck(t, err)
	if ok, _ := predHasVotes(&DB, y.Year); ok {
		t.Fatal("confirmed wipe failed")
	}
	c.setError("editMessageText", &tg.TelegramError{Code: 400, Description: "Bad Request: message to edit not found"})
	s, err := predPublic(bot, &DB, msg, predAction{op: "public"})
	predCheck(t, err)
	if !strings.Contains(s.text, "Восстановить") {
		t.Fatal(s)
	}
	c.setResult("sendMessage", []byte(`{"message_id":888,"chat":{"id":-100,"type":"group"}}`))
	_, err = predPublic(bot, &DB, msg, predAction{op: "restore", year: y.Year, a: 2})
	predCheck(t, err)
	y, err = predLoad(&DB, y.Year, y.Chat)
	predCheck(t, err)
	if y.Invite != 888 || y.privateTest() {
		t.Fatal(y)
	}
}

func TestPredictionPermissionsAndPrivateDelivery(t *testing.T) {
	bot, c := predTest(t)
	msg := testMessage("/predict_admin", testUser(100))
	msg.Chat = tg.Chat{Id: 100, Type: "private"}
	ctx := ext.NewContext(bot, &tg.Update{Message: msg}, nil)
	predCheck(t, predictAdminCommand(bot, ctx))
	calls := c.callsFor("sendMessage")
	if len(calls) != 1 || calls[0].Params["chat_id"] != int64(100) {
		t.Fatal(calls)
	}
	var d predictionDialog
	predCheck(t, DB.First(&d, 100).Error)
	raw := d.Allowed[0]
	x, _ := parsePrediction(raw)
	Config.Admins = nil
	Config.SysAdmin = 500
	denied, handled, err := predAdmin(bot, &DB, 100, 101, x, raw, "")
	if !handled || err != nil || !strings.Contains(denied.text, "нет прав") {
		t.Fatal("revoked admin")
	}
	Config.Admins = []int64{100}
	_, _, err = predAdmin(bot, &DB, 100, 101, x, raw, "")
	predCheck(t, err)
	_, _, err = predAdmin(bot, &DB, 100, 101, x, raw, "")
	if !errors.Is(err, predStale) {
		t.Fatal("callback replay")
	}
	c.clearCalls()
	c.setResult("getMyCommands", []byte("[]"))
	predClick(t, bot, 42, 0, "pd:start:2027")
	if len(c.sentTexts()) != 0 {
		t.Fatal("unsupported server leaked a message")
	}
}

func TestPredictionReminderOwner(t *testing.T) {
	bot, c := predTest(t)
	y := predFixture(t, &DB, 2027)
	c.setMemberStatus(101, "administrator")
	predCheck(t, predChange(&DB, y.Year, y.Chat, func(_ *gorm.DB, y *predictionYear) error {
		d := predictionDialog{Step: "owner"}
		if warning := predSetting(bot, y, &d, "101"); warning != "" {
			return errors.New(warning)
		}
		return nil
	}))
	c.clearCalls()
	predCheck(t, predTick(bot, &DB, y.CloseAt+12))
	predCheck(t, predTick(bot, &DB, y.CloseAt+13))
	calls := c.callsFor("sendMessage")
	if len(calls) != 1 || calls[0].Params["chat_id"] != int64(101) {
		t.Fatal(calls)
	}
}
func TestPredictionChatAdminAccess(t *testing.T) {
	bot, c := predTest(t)
	Config.SysAdmin = 500
	for _, tc := range []struct {
		id    int64
		role  string
		allow bool
	}{
		{100, "member", true}, {500, "member", true}, {400, "administrator", true}, {401, "creator", true}, {300, "member", false}, {42, "member", false},
	} {
		c.clearCalls()
		c.setMemberStatus(tc.id, tc.role)
		m := testMessage("/predict_admin", testUser(tc.id))
		m.Chat = tg.Chat{Id: tc.id, Type: "private"}
		predCheck(t, predictAdminCommand(bot, ext.NewContext(bot, &tg.Update{Message: m}, nil)))
		texts := c.sentTexts()
		if len(texts) != 1 || strings.Contains(texts[0], "Управление прогнозами") != tc.allow || !tc.allow && !strings.Contains(texts[0], "нет прав") {
			t.Fatal(tc, texts)
		}
		for _, call := range c.callsFor("getChatMember") {
			if call.Params["chat_id"] != Config.Chat {
				t.Fatal(call)
			}
		}
	}
	c.clearCalls()
	var d predictionDialog
	predCheck(t, DB.First(&d, 400).Error)
	raw := d.Allowed[0]
	x, _ := parsePrediction(raw)
	_, _, err := predAdmin(bot, &DB, 400, 101, x, raw, "")
	predCheck(t, err)
	c.setMemberStatus(400, "member")
	m := testMessage("2099", testUser(400))
	m.Chat = tg.Chat{Id: 400, Type: "private"}
	m.MessageId = 102
	handled, err := predAdminInput(bot, ext.NewContext(bot, &tg.Update{Message: m}, nil))
	predCheck(t, err)
	if !handled || len(c.sentTexts()) != 1 || !strings.Contains(c.sentTexts()[0], "нет прав") {
		t.Fatal(c.sentTexts())
	}
	c.clearCalls()
	ctx := testContext(bot, "/predict_public", testUser(400))
	ctx.Message.EphemeralMessageId = 101
	ctx.Message.MessageId = 0
	predCheck(t, predictPublicCommand(bot, ctx))
	if len(c.sentTexts()) != 0 {
		t.Fatal("public denial")
	}
	c.setMemberStatus(400, "administrator")
	predCheck(t, predictPublicCommand(bot, ctx))
	if len(c.sentTexts()) != 1 || c.sentTexts()[0] != "Сейчас нет активных опросов" {
		t.Fatal(c.sentTexts())
	}
	c.setError("getChatMember", errors.New("timeout"))
	if canManagePredictions(bot, 400) {
		t.Fatal("fail open")
	}
}
