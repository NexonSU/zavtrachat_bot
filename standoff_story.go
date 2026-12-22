package main

import (
	"fmt"
	"math/rand/v2"
	"strings"
)

func standoffText(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if short, cut := truncateUTF16(s, n-1); cut {
		return short + "…"
	}
	return s
}

var standoffHits = []string{
	"%s стреляет с разворота. %s зажимает рану. «Ты же обещаешь каждый раз, что это последняя встреча».",
	"%s бьёт на звук. %s хватается за простреленную ногу. Второй раз икать уже не хочется.",
	"%s открывает огонь. %s падает с раненым плечом и тут же отползает в сторону. С этого места плохо видно.",
	"%s стреляет из укрытия. %s с пулей в боку ползёт туда же. «Подвинься, я теперь нейтральная сторона».",
	"%s стреляет в темноту. %s вскрикивает. «Извини, по голосу не сразу узнаю».",
	"%s стреляет в упор. %s зажимает рану. «Тебе же теперь меня везти».",
	"%s стреляет на ходу. %s с раной в плече ложится поудобнее. Остальным ещё долго выяснять отношения.",
	"%s бьёт из укрытия. %s прижимает ладонь к ране и просит запомнить, кто всё это начал.",
}

var standoffMisses = []string{
	"%s стреляет мимо. %s из чистой вежливости слегка прихрамывает.",
	"%s целится в упор и промахивается. %s оглядывается, проверяя, видел ли кто-нибудь этот позор.",
	"%s стреляет на звук. %s на всякий случай перестаёт дышать. Храп продолжается.",
	"%s стреляет с разворота. %s успевает и пригнуться, и показать, в какую сторону стрелять.",
	"%s стреляет сквозь дым. %s отзывается из-за спины. «Теплее».",
	"%s стреляет с двух шагов. %s делает шаг навстречу. «Так проще?»",
}

var standoffSpells = []string{
	"%s взмахивает палочкой. %s обжигает пальцы. В воздухе повисает надпись «Сохранить это заклинание?»",
	"%s шепчет заклинание. %s с расшибленным лбом падает на пол. Пол шепчет «Тихо, я тоже притворяюсь».",
	"%s выпускает голубой луч. %s зажимает рану. Из зеркала подсказывают «Слева, у тебя слева».",
	"%s посылает вспышку. %s ударяется о потолок и возвращается с синяком и чьей-то забытой шляпой.",
	"%s колдует из-за портьеры. %s хватается за обожжённую руку. Портьера требует алиби.",
}

// Secondary shots in the archive have a compact factual record. Reserve
// the location-specific punchlines for the highlights shared with chat.
func (v volley) shotRecord(s shot) string {
	from, to := v.players[s.from].name, v.players[s.aim].name
	if s.from == s.aim {
		to = "в себя"
	}
	line := from + " → " + to
	if s.bounce == 1 {
		line += " · рикошет"
	} else if s.bounce == 2 {
		line += " · двойной рикошет"
	}
	switch {
	case s.saved != "":
		return line + " · " + v.players[s.protected].name + " избегает ранения"
	case s.victim < 0:
		return line + " · мимо"
	case s.bounce > 0:
		return line + " → " + v.players[s.victim].name + " · ранение"
	case s.accident != "":
		return line + " · разрыв оружия, ранение"
	default:
		return line + " · попадание"
	}
}

func (v volley) shotLine(s shot, sc standoffScene, variant, stray, reaction int) string {
	from, to := v.players[s.from].name, v.players[s.aim].name
	if s.bounce > 0 {
		openings := []string{
			"🪃 " + from + " " + sc.shot + ". На линии огня — " + to + ". " + sc.ammo + " отскакивает",
			"🪃 " + from + " стреляет с ходу. " + to + " принимает удар в грудь. " + sc.ammo + " отскакивает",
			"🪃 " + from + " бьёт в упор. " + to + " остаётся на ногах. " + sc.ammo + " отскакивает",
			"🪃 " + from + " стреляет сквозь дым. " + to + " на миг замирает. " + sc.ammo + " отскакивает",
			"🪃 " + from + " стреляет с колена. Под ударом — " + to + ". " + sc.ammo + " отскакивает",
			"🪃 " + from + " ловит цель в прицеле. Это " + to + ". " + sc.ammo + " отскакивает",
		}
		lead := openings[variant%len(openings)]
		if sc.ammo == "Заклятие" && variant > 0 {
			lead = "🪃 " + from + " выпускает луч. " + to + " вскидывает руки. Заклятие отскакивает"
		}
		if s.from == s.aim {
			lead = fmt.Sprintf("🪃 %s случайно стреляет в себя. %s отскакивает", from, sc.ammo)
		}
		if s.bounce == 2 {
			lead += " дважды"
		}
		switch {
		case s.saved != "":
			return lead + ". " + v.players[s.protected].name + " уже прощается с жизнью, но выручает " + sc.lucky + "."
		case s.victim == s.from:
			returns := []string{
				" и ранит стрелка. Извиняться приходится перед собой.",
				" и возвращается в ногу стрелка. Оба смотрят вниз.",
				" и ранит стрелка в плечо. «Ладно. Вот это было честно».",
				" и ранит стрелка. «Всё, мы в расчёте?»",
			}
			return lead + returns[reaction%len(returns)]
		case s.victim >= 0:
			wounds := []string{
				" получает ранение и смотрит на обоих. «А я-то тут при чём?»",
				" хватается за плечо. «Я вообще за вас!»",
				" падает с раненой ногой. Удобное место за чужой спиной только что освободилось.",
				" зажимает рану. «Так, стоп. Кто из вас двоих будет платить?»",
				" хватается за бок. «Не отвлекайтесь, я доползу».",
				" получает ранение и требует хотя бы представить стрелка.",
			}
			return lead + ". " + v.players[s.victim].name + wounds[reaction%len(wounds)]
		default:
			impacts := []string{sc.scenery, "со свистом уходит в темноту", "теряется в дыму", "проносится над головами"}
			return lead + " и " + impacts[stray%len(impacts)] + "."
		}
	}
	if s.saved != "" {
		return fmt.Sprintf("🍀 %s %s. %s отступает на шаг. Удар принимает на себя %s. Скептики берут на заметку.", from, sc.shot, to, sc.lucky)
	}
	if s.from == s.aim {
		switch {
		case s.accident != "":
			return "💥 " + from + " стреляет. Оружие разлетается в руках. В раненой ладони остаётся чек."
		case s.victim < 0:
			return "💨 " + from + " оступается при выстреле. " + sc.ammo + " проходит впритирку к ноге."
		default:
			return "🩸 " + from + " стреляет себе в ногу. На секунду все остальные перестают стрелять из уважения к самостоятельности."
		}
	}
	if s.victim < 0 {
		if variant == 0 {
			return fmt.Sprintf("💨 "+sc.miss, from, to)
		}
		return fmt.Sprintf("💨 "+standoffMisses[(variant-1)%len(standoffMisses)], from, to)
	}
	if variant < len(sc.hits) {
		return fmt.Sprintf("💥 "+sc.hits[variant], from, to)
	}
	more := standoffHits
	if sc.ammo == "Заклятие" {
		more = standoffSpells
	}
	return fmt.Sprintf("🩸 "+more[(variant-len(sc.hits))%len(more)], from, to)
}

// Prefer shots that tell us more than an ordinary hit, but never let a
// second shot from one player displace another player from the public story.
func (s shot) priority() int {
	switch {
	case s.victim == s.from:
		return 5
	case s.bounce > 0 && s.victim >= 0:
		return 3
	case s.bounce > 0:
		return 1
	case s.saved != "":
		return 2
	case s.victim >= 0:
		return 4
	default:
		return 0
	}
}

// Send up to twelve edits in a minute. If a single batch alone would
// overflow a message, shorten only its live captions, keeping the full log.
const standoffEdits = 12

func (v volley) story(sc standoffScene, r *rand.Rand) (frames []string, log []string, personal []string) {
	chosen := make([]int, len(v.players))
	for i := range chosen {
		chosen[i] = -1
	}
	// Keep the strongest ricochet in the public cut without crowding out
	// direct hits when several shooters fire at the same protected player.
	rebound := -1
	for i, s := range v.shots {
		if s.bounce > 0 && (rebound < 0 || s.priority() > v.shots[rebound].priority()) {
			rebound = i
		}
		last := chosen[s.from]
		if last < 0 || s.priority() > v.shots[last].priority() {
			chosen[s.from] = i
		}
	}

	if rebound >= 0 {
		shooter := v.shots[rebound].from
		if v.shots[chosen[shooter]].victim != shooter {
			chosen[shooter] = rebound
		}
	}
	// Choose the scene-specific lines for the highlights first. Reuse those
	// exact lines in the chronological log and each affected player's report.
	log = make([]string, len(v.shots))
	hits := r.Perm(len(sc.hits))
	poolSize := len(standoffHits)
	if sc.ammo == "Заклятие" {
		poolSize = len(standoffSpells)
	}
	for _, i := range r.Perm(poolSize) {
		hits = append(hits, len(sc.hits)+i)
	}
	misses := []int{0}
	for _, i := range r.Perm(len(standoffMisses)) {
		misses = append(misses, i+1)
	}
	var hit, miss, rebounds, stray int
	reaction := r.IntN(12)
	var shooters []int
	for i, s := range v.shots {
		if chosen[s.from] != i {
			continue
		}
		variant := 0
		switch {
		case s.bounce > 0:
			variant = rebounds
			rebounds++
		case s.saved != "" || s.from == s.aim:
		case s.victim >= 0:
			variant = hits[hit%len(hits)]
			hit++
		default:
			variant = misses[miss%len(misses)]
			miss++
		}
		log[i] = v.shotLine(s, sc, variant, stray, reaction+rebounds)
		if s.bounce > 0 && s.victim < 0 && s.saved == "" {
			stray++
		}
		frames = append(frames, log[i])
		shooters = append(shooters, s.from)
	}
	if len(frames) > standoffEdits {
		// For a large crowd even one edit can cover dozens of shooters.
		for b := range standoffEdits {
			first, last := b*len(frames)/standoffEdits, (b+1)*len(frames)/standoffEdits
			if _, over := truncateUTF16(strings.Join(frames[first:last], "\n"), 2650); !over {
				continue
			}
			for i := first; i < last; i++ {
				frames[i] = "💥 " + v.players[shooters[i]].name + " стреляет."
			}
		}
	}
	personal = make([]string, len(v.players))
	own := make([][]string, len(v.players))
	incoming := make([][]string, len(v.players))
	for i, s := range v.shots {
		if log[i] == "" {
			log[i] = v.shotRecord(s)
		}
		line := log[i]
		own[s.from] = append(own[s.from], line)
		if s.bounce > 0 && s.aim != s.from {
			incoming[s.aim] = append(incoming[s.aim], line)
		}
		dest := s.victim
		if s.saved != "" {
			dest = s.protected
		}
		if dest >= 0 && dest != s.from && !(dest == s.aim && s.bounce > 0) {
			incoming[dest] = append(incoming[dest], line)
		}
	}
	for i := range personal {
		personal[i] = "🎯 Твои выстрелы\n" + strings.Join(own[i], "\n")
		if len(incoming[i]) > 0 {
			personal[i] += "\n\nВ тебя\n" + strings.Join(incoming[i], "\n")
		}
	}
	var extras []string
	for _, p := range v.players {
		switch p.perk {
		case "арсенал":
			extras = append(extras, "🔫 "+p.name+" берёт второе оружие. Всего 12 выстрелов.")
		case "хмель":
			extras = append(extras, "🥃 "+p.name+" едва держится на ногах. Прицел сбивается.")
		case "подделка":
			extras = append(extras, "🧵 "+p.name+" обнаруживает, что подкладка куртки пуста. Пластин нет.")
		case "лекарь":
			if p.wounds > 1 {
				extras = append(extras, "🩹 "+p.name+" получает первую помощь. Срок восстановления сокращён вдвое.")
			}
		}
	}
	log = append(extras, log...)
	return
}

// Keep complete lines even when a large cast outgrows one Telegram message.
func standoffLive(header string, frames []string) string {
	start := len(frames)
	units := betTextUnits(header) + 60
	for start > 0 {
		units += betTextUnits(frames[start-1]) + 1
		if units > 3000 {
			break
		}
		start--
	}
	if start > 0 {
		header += fmt.Sprintf("\nВыстрелы %d–%d · полная запись в хронике", start+1, len(frames))
	}
	return header + "\n\n" + strings.Join(frames[start:], "\n")
}

func (v volley) final(header string, frames, log []string, host int64) (public, archive string) {
	wounds, minutes, safe, reflected := v.tally()
	summary := fmt.Sprintf("🏁 Итоги · участников — %d\nВыстрелов — %d · ранений — %d\nБез ранений — %d · суммарный мьют — %d мин", len(v.players), len(v.shots), wounds, safe, minutes)
	if reflected > 0 {
		summary += fmt.Sprintf("\n🪃 Рикошетов — %d", reflected)
	}
	awards := v.awards(host)
	if awards != "" {
		summary += "\n\n" + awards
	}
	var results []string
	for _, p := range v.players {
		results = append(results, p.outcome())
	}
	resultsText := summary + "\n\n" + strings.Join(results, "\n")
	story := strings.Join(frames, "\n")
	public = header + "\n\n" + story + "\n\n" + resultsText
	archive = header + "\n\n" + resultsText
	if len(log) > 0 {
		archive += "\n\n📜 Все выстрелы и события\n" + strings.Join(log, "\n")
	}
	if _, over := truncateUTF16(public, 3000); over {
		public = header + "\n\n" + resultsText
		if _, over := truncateUTF16(public, 3000); over {
			public = header + "\n\n" + summary + "\n\nВсе результаты — в хронике."
		}
	}
	return
}
