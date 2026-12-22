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

func (v volley) shotLine(s shot, sc standoffScene, variant, stray int) string {
	from, to := v.players[s.from].name, v.players[s.aim].name
	var lead string
	switch s.bounce {
	case "админ":
		lead = []string{
			"🪃 " + from + " целится. Под ударом " + to + ". На пути — " + sc.shield + ". Рикошет!",
			"🪃 " + from + " открывает огонь. " + to + " даже не моргает. Срабатывает защита — " + sc.shield + ". Рикошет!",
			"🪃 " + from + " бьёт точно в цель. Но цель — админ " + to + ". Звенит " + sc.shield + ". Рикошет!",
			"🪃 " + from + " рискует проверить админские права. " + to + " проходит проверку. Рикошет!",
			"🪃 " + from + " бьёт наверняка. " + to + " предъявляет иммунитет. Рикошет!",
			"🪃 " + from + " стреляет. " + to + " отклоняет входящий запрос. Рикошет!",
			"🪃 " + from + " пробует обойти защиту. " + to + " остаётся без царапин. Рикошет!",
			"🪃 " + from + " целится в значок. " + to + " успевает его отполировать. Рикошет!",
		}[variant%8]
		if s.from == s.aim {
			lead = "🪃 " + from + " случайно стреляет в себя. Выручает " + sc.shield + ". Рикошет!"
		}
	case "отражение и админ":
		lead = "🪃 " + to + " отражает выстрел. " + from + " отвечает правами администратора. Двойной рикошет!"
	case "отражение":
		lead = "🪃 " + from + " атакует. " + to + " возвращает посылку отправителю. Рикошет!"
	}
	if lead != "" {
		if s.accident != "" {
			lead = "💥 Авария оружия! " + lead
		}
		if s.saved == "" && s.victim < 0 {
			obstacles := []string{sc.scenery, "уходит куда-то вверх", "выбивает искры из камня", "теряется в дыму", "свистит над головами", "пролетает в миллиметре от уха ближайшего свидетеля", "исчезает из поля зрения", "чудом никого не задевает"}
			return lead + " " + sc.ammo + " " + obstacles[stray%len(obstacles)] + "."
		}
		if s.victim >= 0 {
			if s.victim == s.from {
				return lead + " 🩸 Выстрел возвращается отправителю. Ранение получает " + from + "."
			}
			return lead + " 🩸 Ранение получает " + v.players[s.victim].name + "."
		}
	}
	if s.saved != "" {
		if lead == "" {
			lead = "🍀 " + from + " атакует."
		}
		guard := map[string]string{"щит": sc.lucky, "чемодан": "чемодан с двойным дном", "сюжетная броня": "контракт на три продолжения", "помощь": "мгновенная помощь лекаря", "броня": "бронежилет"}[s.saved]
		return lead + " " + v.players[s.protected].name + " избегает ранения. Спасает " + guard + "."
	}
	if s.victim < 0 {
		if s.from == s.aim {
			return "😅 " + from + " едва не попадает в себя. На этот раз мимо."
		}
		return fmt.Sprintf(standoffMisses[variant%len(standoffMisses)], from, to)
	}
	if s.accident != "" {
		return "💥 " + from + " проверяет оружие. Оно разваливается прямо в руках. Одно ранение в счёт производителя."
	}
	if s.victim == s.from {
		return fmt.Sprintf(standoffAccidents[variant%len(standoffAccidents)], from)
	}
	return fmt.Sprintf(standoffHits[variant%len(standoffHits)], from, to)
}

var standoffHits = []string{
	"🩸 %s ловит момент. %s хватается за плечо.",
	"💥 %s стреляет из укрытия. %s получает ранение и начинает искать укрытие получше.",
	"🩸 %s целится в самую гущу. %s как раз там. Попадание!",
	"💥 %s стреляет почти не глядя. %s получает ранение и требует посмотреть повтор.",
	"🩸 %s попадает с разворота. %s теперь точно против продолжения переговоров.",
	"💥 %s выбирает цель. %s не успевает пригнуться. Есть попадание.",
	"🩸 %s ловит движение краем глаза. Секунду спустя %s зажимает рану.",
	"💥 %s бьёт на звук. %s получает ранение и зарекается чихать в бою.",
	"🩸 %s стреляет в темноту. Из темноты выходит %s с очень конкретной претензией. Ранение.",
	"💥 %s закрывает глаза и стреляет. %s открывает глаза и видит кровь.",
}
var standoffMisses = []string{
	"💨 %s стреляет. %s пригибается по совершенно другому поводу. Мимо.",
	"💨 %s берёт на прицел. %s в этот момент делает шаг в сторону. Мимо.",
	"💨 %s целится в упор. %s смотрит с недоумением. Обоим неловко.",
	"💨 %s стреляет в силуэт. %s с интересом наблюдает со стороны.",
	"💨 %s целится слишком долго. %s успевает уйти с линии огня.",
	"💨 %s промахивается. %s благодарит за понимание.",
}
var standoffAccidents = []string{
	"🤡 %s пытается повторить трюк из кино и попадает в себя. В кино была вторая попытка.",
	"🤡 %s получает ранение. Подозреваемый и потерпевший — одно лицо.",
	"🤡 %s проверяет, почему оружие не стреляет. Теперь стреляет. В ногу.",
	"🤡 %s попадает в себя. Следствие исключает участие третьих лиц.",
	"🤡 %s меняет хват. Минус одно целое колено.",
}

func (v volley) ending(sc standoffScene, host int64) string {
	wounds, _, safe, _ := v.tally()
	switch {
	case v.peace:
		return "🕊 Впервые в истории переговоров кто-то прочитал договор. Всем всё подходит. Оружие убирают."
	case wounds == 0 && v.adminBounces() > 0:
		return "Все целы. Декорации просят снять с администраторов полномочия."
	case wounds == 0:
		return "Ни царапины. Репутация присутствующих восстановлению не подлежит."
	case safe == 0:
		return "Все ранены. Впервые за вечер наступает полное взаимопонимание."
	}
	for _, p := range v.players {
		if p.id == host && p.wounds > 0 && safe == len(v.players)-1 {
			return "Пострадал только организатор. Похоже, все давно ждали этого приглашения."
		}
	}
	return sc.end
}

// A short public cut and the complete log are built from the same shots.
// Always retain a representative administrator deflection before ordinary misses.
func (v volley) story(sc standoffScene, host int64, r *rand.Rand) (frames []string, log []string, personal []string) {
	personal = make([]string, len(v.players))
	frames = []string{sc.setup}
	if v.peace {
		return append(frames, v.ending(sc, host)), nil, personal
	}
	starter := v.players[r.IntN(len(v.players))].name
	openers := []string{
		"%s первым делом достаёт %s. Остальные делают свои выводы.",
		"%s предлагает решить всё миром и на всякий случай достаёт %s.",
		"%s просит минутку внимания. Для убедительности приходится достать %s.",
		"%s кладёт на видное место %s. У всех сразу появляются встречные предложения.",
		"%s достаёт %s. Сразу несколько человек вспоминают, что им пора.",
		"%s поднимает %s. Кто-то шепчет, что это ещё можно объяснить.",
		"%s достаёт %s и предлагает проголосовать. Воздержавшихся нет.",
		"%s уверяет, что держит ситуацию под контролем. Пока получается держать только %s.",
	}
	frames = append(frames, sc.trigger+" "+fmt.Sprintf(openers[r.IntN(len(openers))], starter, sc.weapon))
	var extras []string
	for _, p := range v.players {
		switch p.perk {
		case "арсенал":
			extras = append(extras, "🔥 "+p.name+" достаёт запасное оружие. Теперь зарядов двенадцать.")
		case "хмель":
			extras = append(extras, "🥴 "+p.name+" видит всех вдвойне. Сложнее прицелиться, зато движения непредсказуемы.")
		case "подделка":
			extras = append(extras, "🧵 "+p.name+" находит на броне этикетку «Реквизит».")
		case "лекарь":
			if p.wounds > 1 {
				extras = append(extras, "🩹 "+p.name+" получает помощь. Срок восстановления сокращён вдвое с округлением вверх.")
			}
		}
	}
	var buckets [4][]int
	var variants [5]int
	for i := range variants {
		variants[i] = r.IntN(100)
	}
	variants[0] = r.IntN(3) // Open with a shield specific to this setting.
	stray := 0
	own := make([][]string, len(v.players))
	incoming := make([][]string, len(v.players))
	for i, s := range v.shots {
		priority := 3
		switch {
		case strings.Contains(s.bounce, "админ"):
			priority = 0
		case s.saved != "" || s.victim == s.from || s.bounce != "":
			priority = 1
		case s.victim >= 0:
			priority = 2
		}
		buckets[priority] = append(buckets[priority], i)
		kind := priority
		if s.victim == s.from && s.bounce == "" {
			kind = 4
		}
		line := v.shotLine(s, sc, variants[kind], stray)
		variants[kind]++
		if s.bounce != "" && s.victim < 0 && s.saved == "" {
			stray++
		}
		log = append(log, line)
		desc := v.players[s.aim].name
		if s.aim == s.from {
			desc = "в себя"
		}
		switch {
		case s.saved != "":
			desc += " · спасение"
		case s.victim >= 0:
			desc += " · ранение"
		default:
			desc += " · мимо"
		}
		if s.bounce != "" || s.saved != "" {
			desc = line
		}
		own[s.from] = append(own[s.from], desc)
		if s.aim != s.from && s.bounce != "" {
			incoming[s.aim] = append(incoming[s.aim], line)
		}
		dest := s.victim
		if s.saved != "" {
			dest = s.protected
		}
		if dest >= 0 && dest != s.from && !(dest == s.aim && s.bounce != "") {
			incoming[dest] = append(incoming[dest], line)
		}
	}
	for i := range personal {
		personal[i] = "🎯 Твои выстрелы\n" + strings.Join(own[i], "\n")
		if len(incoming[i]) > 0 {
			personal[i] += "\n\n🛡 В тебя\n" + strings.Join(incoming[i], "\n")
		}
	}
	chosen := make(map[int]bool)
	for priority, list := range buckets {
		for _, i := range list {
			if len(chosen) >= 8 || (priority == 3 && len(chosen) >= 5) {
				break
			}
			chosen[i] = true
		}
	}
	if len(extras) > 0 {
		frames = append(frames, extras[0])
	}
	for i, line := range log {
		if chosen[i] {
			frames = append(frames, line)
		}
	}
	log = append(extras, log...)
	frames = append(frames, "💨 "+v.ending(sc, host))
	return
}

func (v volley) final(header string, frames, log []string, host int64) (public, archive string) {
	wounds, minutes, safe, reflected := v.tally()
	summary := fmt.Sprintf("🏁 Итоги · участников — %d\nВыстрелов — %d · ранений — %d\nБез ранений — %d · мьют — %d мин", len(v.players), len(v.shots), wounds, safe, minutes)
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
	story := strings.Join(frames, "\n\n")
	public = header + "\n\n" + story + "\n\n" + resultsText
	archive = public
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
