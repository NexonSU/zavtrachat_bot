package main

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
)

func TestStandoffRicochet(t *testing.T) {
	r := rand.New(rand.NewPCG(11, 23))
	v := volley{players: []fighter{{name: "Котек", admin: true}, {name: "Автор"}, {name: "Друг"}}}
	for i := range 120 {
		v.fire(i%2, 0, true, false, []int{1, 2}, r)
	}
	v.players[1].perk = "отражение"
	v.fire(0, 1, true, false, []int{1, 2}, r)
	if v.players[0].reflected != 121 || v.players[0].wounds != 0 || v.players[2].wounds == 0 || v.players[1].self == 0 {
		t.Fatal(v.players)
	}
	for _, sc := range standoffScenes {
		frames, log, personal := v.story(sc, r)
		if !strings.Contains(strings.Join(frames, " "), "отскакивает") || !strings.Contains(personal[0], "рикошет") || len(log) != 121 {
			t.Fatal(sc.place)
		}
		for _, s := range v.shots {
			if s.bounce == 0 || s.victim == 0 {
				t.Fatal(s)
			}
		}
	}
	admin := volley{players: []fighter{{admin: true}, {admin: true}}}
	admin.fire(1, 0, true, false, nil, r)
	if admin.shots[0].victim != -1 || admin.players[0].reflected != 1 {
		t.Fatal(admin)
	}
}

func TestStandoffSimulation(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	if len(standoffScenes) != 12 {
		t.Fatal(len(standoffScenes))
	}
	for i, n := range []int{0, 1, 3, 5, 10, 20, 60, 60} {
		if (fighter{wounds: i}).penalty() != n {
			t.Fatal(i)
		}
	}
	var self, bonus, protections int
	for round := range 2000 {
		players := make([]fighter, 2+round%15)
		for i := range players {
			players[i] = fighter{id: int64(i + 1), admin: i%4 == 0, name: fmt.Sprintf("Игрок%d", i)}
		}
		v := playStandoff(players, r)
		hits := 0
		for _, s := range v.shots {
			if s.victim >= 0 {
				hits++
			}
			if s.aim == s.from && s.victim == s.from {
				self++
			}
			if s.saved != "" {
				protections++
			}
		}
		total := 0
		for _, p := range players {
			if p.admin && p.wounds > 0 {
				t.Fatal(p)
			}
			if p.shots == 12 {
				bonus++
			} else if p.shots != 6 {
				t.Fatal(p)
			}
			total += p.shots
		}
		wounds, _, _, _ := v.tally()
		if hits != wounds || total != len(v.shots) {
			t.Fatal(v)
		}
	}
	if self*bonus*protections == 0 {
		t.Fatal(self, bonus, protections)
	}
}

func TestStandoffLarge(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 3))
	players := make([]fighter, 500)
	for i := range players {
		players[i] = fighter{id: int64(i + 1), name: strings.Repeat("🗿", 12), admin: i%5 == 1}
	}
	v := playStandoff(players, r)
	frames, log, personal := v.story(standoffScenes[9], r)
	header := strings.Repeat("я", 200)
	public, archive := v.final(header, frames, log, 1)
	if len(frames) != 500 || len(personal) != 500 || len(log) < 3000 || !strings.Contains(public, "в хронике") || !strings.Contains(archive, "Все выстрелы") {
		t.Fatal(public)
	}
	for b := range standoffEdits {
		first, last := b*len(frames)/standoffEdits, (b+1)*len(frames)/standoffEdits
		if !strings.HasSuffix(standoffLive(header, frames[:last]), strings.Join(frames[first:last], "\n")) {
			t.Fatal("skipped shooter in batch", b)
		}
	}
	for _, s := range []string{public, standoffLive(header, frames)} {
		if _, long := truncateUTF16(s, 3000); long {
			t.Fatal("oversized", s)
		}
	}
	pages := splitTelegramText(archive)
	if len(pages) < 2 || strings.Join(pages, "") != archive {
		t.Fatal("pages truncated")
	}
}

func clickStandoff(bot *gotgbot.Bot, id, msg int64, action string) error {
	m := testMessage("", &gotgbot.User{Id: bot.Id, IsBot: true})
	m.MessageId = msg
	ctx := testCallbackContext(bot, m, testUser(id))
	ctx.CallbackQuery.Data = "ms:" + action
	return StandoffCallback(bot, ctx)
}

func TestStandoffLifecycle(t *testing.T) {
	bot, c := setupTestEnv(t)
	c.setResult("getChatAdministrators", []byte(`[{"status":"creator","user":{"id":42,"first_name":"Тест"}},{"status":"administrator","user":{"id":43,"first_name":"Котек"}}]`))
	ctx := testContext(bot, "/mexicanstandoff@testbot С наступающим <&>", testUser(42))
	ctx.Message.IsTopicMessage = true
	ctx.Message.MessageThreadId = 99
	var start time.Time
	var last time.Duration
	err := runStandoff(bot, ctx, rand.New(rand.NewPCG(32, 97)), func(when time.Time) {
		if start.IsZero() {
			start = when.Add(-5 * time.Second)
			var wg sync.WaitGroup
			for id := int64(43); id < 49; id++ {
				for range 4 {
					wg.Go(func() {
						if err := clickStandoff(bot, id, 555, "join"); err != nil {
							t.Error(err)
						}
					})
				}
			}
			wg.Wait()
			for _, id := range []int64{48, 48} {
				if err := clickStandoff(bot, id, 555, "leave"); err != nil {
					t.Fatal(err)
				}
			}
			if err := clickStandoff(bot, 49, 999, "join"); err != nil {
				t.Fatal(err)
			}
		}
		last = when.Sub(start)
		if last > time.Minute {
			if err := clickStandoff(bot, 99, 555, "join"); err != nil {
				t.Fatal(err)
			}
		}
		if len(c.callsFor("restrictChatMember")) != 0 {
			t.Fatal("early mute")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if last != 2*time.Minute || standoffLobby.current != nil {
		t.Fatal(last)
	}
	calls := c.callsFor("sendMessage")
	if len(calls) != 1 || calls[0].Params["message_thread_id"] != int64(99) || !strings.Contains(c.sentTexts()[0], "«С наступающим <&>»") {
		t.Fatal(calls)
	}
	edits := c.callsFor("editMessageText")
	for _, call := range edits {
		if call.Params["message_id"] != int64(555) {
			t.Fatal(call)
		}
	}
	final := edits[len(edits)-1].Params["text"].(string)
	previous := edits[len(edits)-2].Params["text"].(string)
	if !strings.HasPrefix(final, previous) || !strings.Contains(final, "Итоги · участников — 6") || strings.Contains(final, "🛡") || strings.Contains(strings.ToLower(final), "админ") {
		t.Fatal(final)
	}
	if len(edits) != 11+1+6+1 {
		t.Fatal("unexpected number of edits", len(edits))
	}
	for i, call := range edits[12:18] {
		body := strings.SplitN(call.Params["text"].(string), "\n\n", 2)[1]
		if strings.Count(body, "\n") != i || strings.Contains(body, "\n\n") {
			t.Fatal(body)
		}
	}
	t.Log(final)
	var rows []StandoffResult
	if err := DB.Find(&rows).Error; err != nil || len(rows) != 7 {
		t.Fatal(err, len(rows))
	}
	if len(c.callsFor("restrictChatMember")) == 0 {
		t.Fatal("no mutes")
	}
	for _, row := range rows {
		if row.UserID == 48 || row.UserID == 99 || row.UserID == 49 {
			t.Fatal(row)
		}
		if muteSeconds(t, row.UserID) != int64(row.Minutes*60) {
			t.Fatal(row)
		}
	}
	if err := clickStandoff(bot, 42, 555, "me"); err != nil {
		t.Fatal(err)
	}
	if err := clickStandoff(bot, 99, 555, "me"); err != nil {
		t.Fatal(err)
	}
	if err := clickStandoff(bot, 99, 555, "log"); err != nil {
		t.Fatal(err)
	}
	if err := Duelstats(bot, testContext(bot, "/duelstats", testUser(42))); err != nil {
		t.Fatal(err)
	}
	texts := c.sentTexts()
	if len(texts) != 4 || !strings.Contains(texts[1], "Попаданий") || !strings.Contains(texts[2], "Итоги") || !strings.Contains(texts[3], "организовано — 1") {
		t.Fatal(texts)
	}
	for _, call := range c.callsFor("sendMessage")[1:] {
		if call.Params["ephemeral_message_parameters"] == nil {
			t.Fatal("public details")
		}
	}
}

func TestStandoffRestrictionSafety(t *testing.T) {
	bot, c := setupTestEnv(t)
	c.setMemberStatus(3, "restricted")
	c.setMemberStatus(4, "administrator")
	c.setMemberStatus(5, "left")
	v := volley{players: []fighter{{id: 2, wounds: 5, admin: true}, {id: 3, wounds: 2}, {id: 4, wounds: 3}, {id: 5, wounds: 5}, {id: 6, wounds: 3}, {id: 7}}}
	v.applyMutes(bot, -100, testUser(2))
	calls := c.callsFor("restrictChatMember")
	if len(calls) != 1 || calls[0].Params["user_id"] != int64(6) || v.players[4].minutes != 5 {
		t.Fatal(calls)
	}
	var event MuteEvent
	if err := DB.First(&event).Error; err != nil || event.Source != "mexicanstandoff" || event.ActorID != 2 || event.UntilDate-time.Now().Unix() < 295 {
		t.Fatal(err, event)
	}
	c.setError("restrictChatMember", errors.New("permission denied"))
	v.players[4].minutes = 0
	v.applyMutes(bot, -100, testUser(2))
	if v.players[4].minutes != 0 {
		t.Fatal("failed mute was counted")
	}
}

func TestStandoffCancelled(t *testing.T) {
	bot, c := setupTestEnv(t)
	for _, join := range []bool{false, true} {
		c.clearCalls()
		err := runStandoff(bot, testContext(bot, "/mexicanstandoff", testUser(42)), rand.New(rand.NewPCG(1, 2)), func(time.Time) {
			if join {
				_ = clickStandoff(bot, 43, 555, "join")
			}
		})
		edits := c.callsFor("editMessageText")
		if err != nil || len(c.callsFor("restrictChatMember")) > 0 || !strings.Contains(edits[len(edits)-1].Params["text"].(string), "без мьютов") {
			t.Fatal(err, edits)
		}
	}
}

func TestStandoffPostgres(t *testing.T) {
	bot, c := setupTestEnv(t)
	c.setResult("editEphemeralMessageText", []byte("true"))
	dsn := isolatedPostgresDSN(t)
	db, err := DataBaseInit(dsn)
	if err != nil {
		t.Fatal(err)
	}
	closeTestDB(t, &db)
	DB = db
	a := fighter{id: 42, name: "Имя <А>", shots: 6, hits: 1}
	b := fighter{id: 43, name: "Б", shots: 6, wounds: 1, minutes: 1}
	v := volley{players: []fighter{a, b}, shots: []shot{{from: 0, aim: 1, victim: 1}}}
	if err := v.save(Config.Chat, 555, 42, strings.Repeat("💥", 2200), []string{"первая", "вторая"}); err != nil {
		t.Fatal(err)
	}
	if err := v.save(Config.Chat, 555, 42, "duplicate", []string{"", ""}); err == nil {
		t.Fatal("duplicate archive")
	}
	if muteSeconds(t, 43) != 60 || statTotal(t, 8, 43) != 1 {
		t.Fatal("duplicated counters")
	}
	reopened, err := DataBaseInit(dsn)
	if err != nil {
		t.Fatal(err)
	}
	closeTestDB(t, &reopened)
	DB = reopened
	summary, err := standoffStats(43)
	if err != nil || !strings.Contains(summary, "Имя &lt;А&gt; (1)") {
		t.Fatal(err, summary)
	}
	if err := clickStandoff(bot, 42, 555, "log"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(c.sentTexts()[0], "1 / 2") {
		t.Fatal("missing pagination")
	}
	m := testMessage("", &gotgbot.User{Id: bot.Id, IsBot: true})
	m.EphemeralMessageId = 77
	m.ReceiverUser = testUser(42)
	for _, id := range []int64{43, 42} {
		ctx := testCallbackContext(bot, m, testUser(id))
		ctx.CallbackQuery.Data = "ms:log:555:1"
		if err := StandoffCallback(bot, ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(c.callsFor("editEphemeralMessageText")) != 1 {
		t.Fatal("wrong recipient")
	}
}

func TestStandoffBusyAndRouting(t *testing.T) {
	bot, c := setupTestEnv(t)
	active := &standoffGame{chat: Config.Chat, msg: 555, until: time.Now().Add(time.Minute)}
	standoffLobby.Lock()
	standoffLobby.current = active
	standoffLobby.Unlock()
	t.Cleanup(func() { standoffLobby.Lock(); standoffLobby.current = nil; standoffLobby.Unlock() })
	d := newBotDispatcher()
	registerBotHandlers(d)
	msg := testMessage("/mexicanstandoff@testbot", testUser(40))
	if err := d.ProcessUpdate(bot, &gotgbot.Update{Message: msg}, nil); err != nil {
		t.Fatal(err)
	}
	if len(c.sentTexts()) != 1 || !strings.Contains(c.sentTexts()[0], "уже идёт") {
		t.Fatal(c.sentTexts())
	}
	msg.Chat.Id = Config.ReserveChat
	if err := d.ProcessUpdate(bot, &gotgbot.Update{Message: msg}, nil); err != nil {
		t.Fatal(err)
	}
	if len(c.sentTexts()) != 1 {
		t.Fatal("wrong chat")
	}
	invitation := testMessage("", &gotgbot.User{Id: bot.Id, IsBot: true})
	invitation.MessageId = 555
	cb := testCallbackContext(bot, invitation, testUser(43))
	cb.CallbackQuery.Data = "ms:join"
	if err := d.ProcessUpdate(bot, cb.Update, nil); err != nil {
		t.Fatal(err)
	}
	if len(active.roster) != 1 || active.roster[0].id != 43 {
		t.Fatal(active.roster)
	}
}

func TestStandoffOneShotPerPlayer(t *testing.T) {
	r := rand.New(rand.NewPCG(1234, 56))
	for _, sc := range standoffScenes {
		for _, n := range []int{2, 4, 6, 12, 16, 30} {
			players := make([]fighter, n)
			for i := range players {
				players[i] = fighter{id: int64(i + 1), name: fmt.Sprintf("Игрок%02d", i), admin: i%3 == 0}
			}
			v := playStandoff(players, r)
			highlights, log, personal := v.story(sc, r)
			if len(highlights) != n {
				t.Fatalf("expected %d, got %d", n, len(highlights))
			}
			selected := map[string]bool{}
			for _, line := range highlights {
				parts := strings.Fields(line)
				if len(parts) < 3 || selected[parts[1]] || strings.Contains(line, "\n") {
					t.Fatal(line)
				}
				selected[parts[1]] = true
			}
			for _, p := range players {
				if !selected[p.name] {
					t.Fatal(p.name)
				}
			}
			allShots := log[len(log)-len(v.shots):]
			for i, s := range v.shots {
				if !strings.Contains(allShots[i], players[s.from].name) || !strings.Contains(personal[s.from], allShots[i]) {
					t.Fatal(allShots[i])
				}
			}
			public, archive := v.final("Заголовок", highlights, log, 1)
			if n <= 6 && !strings.Contains(public, "\n\n"+strings.Join(highlights, "\n")+"\n\n🏁") {
				t.Fatal(public)
			}
			for _, line := range highlights {
				if !strings.Contains(archive, line) {
					t.Fatal(line)
				}
			}
			for _, text := range append(personal, public, archive) {
				lower := strings.ToLower(text)
				for _, bad := range []string{"админ", "иммунитет", "последний герой", "%!"} {
					if strings.Contains(lower, bad) {
						t.Fatalf("found %s in %s", bad, text)
					}
				}
			}
		}
	}
}

func TestStandoffInvitationAndAccuracy(t *testing.T) {
	for _, sc := range standoffScenes {
		g := standoffGame{scene: sc, title: " «Тестируем»\n" + sc.place, roster: []fighter{{name: "Игорь"}, {name: "Ева"}}}
		for sec := 60; sec > 0; sec -= 5 {
			msg := g.invitation(sec)
			for _, bad := range []string{"мьют", "заряд", "самострел", "рикошет", "админ", "правил"} {
				if strings.Contains(strings.ToLower(msg), bad) {
					t.Fatal(msg)
				}
			}
			if !strings.Contains(msg, "Игорь, Ева") || !strings.Contains(msg, fmt.Sprintf("До начала — %d сек.", sec)) {
				t.Fatal(msg)
			}
		}
	}
	r := rand.New(rand.NewPCG(100, 300))
	var wounds, shots, safe int
	const games = 10000
	for range games {
		v := playStandoff(make([]fighter, 6), r)
		n, _, untouched, _ := v.tally()
		wounds += n
		shots += len(v.shots)
		safe += untouched
	}
	t.Logf("%d games: %d wounds in %d shots, %d of %d unhurt", games, wounds, shots, safe, games*6)
	if standoffAccuracy != 50 || wounds*100/shots < 45 || wounds*100/shots > 53 || safe > games*6/10 {
		t.Fatal(wounds, shots, safe)
	}
}

func TestStandoffComedyOnlyOnce(t *testing.T) {
	r := rand.New(rand.NewPCG(92, 2))
	for _, sc := range standoffScenes {
		v := volley{players: make([]fighter, 6)}
		for i := range v.players {
			v.players[i].name = fmt.Sprintf("Игрок%d", i)
		}
		for range 6 {
			for i := range v.players {
				v.fire(i, (i+1)%6, true, false, nil, r)
			}
		}
		frames, log, _ := v.story(sc, r)
		if len(frames) != 6 || len(log) != 36 {
			t.Fatal(sc.place)
		}
		for _, tmpl := range sc.hits {
			parts := strings.Split(tmpl, "%s")
			if len(parts) != 3 || strings.Count(strings.Join(log, "\n"), parts[2]) != 1 {
				t.Errorf("scene missing or repeated: %s", tmpl)
			}
		}
		for _, line := range log[6:] {
			if !strings.Contains(line, " → ") || !strings.HasSuffix(line, " · попадание") {
				t.Fatal(line)
			}
		}
	}
}
