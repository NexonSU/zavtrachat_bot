package main

import (
	"fmt"
	"math/rand/v2"
	"strings"
)

type fighter struct {
	id                           int64
	name                         string
	admin                        bool
	perk                         string
	shots, hits, wounds, minutes int
	reflected, self              int
}

type volley struct {
	players []fighter
	shots   []shot
}

type shot struct {
	from, aim         int
	victim, protected int // -1 when no wound was inflicted
	bounce            int // number of deflections before the final impact
	saved, accident   string
}

const standoffAccuracy = 50

var standoffMinutes = [...]int{0, 1, 3, 5, 10, 20, 60}
var standoffPerks = []string{"щит", "броня", "чемодан", "отражение", "хмель", "арсенал", "лекарь", "сюжетная броня", "помощь", "подделка", "брак"}

func (p fighter) penalty() int {
	n := standoffMinutes[min(p.wounds, 6)]
	if p.perk == "лекарь" {
		n = (n + 1) / 2
	}
	return n
}

// A shuffled circle with a non-zero shift gives everyone exactly one incoming
// and one outgoing shot per pass. Accidents, perks and rebounds can change it.
func playStandoff(players []fighter, r *rand.Rand) volley {
	v := volley{players: players}
	var ordinary []int
	selfAt := make([]int, len(players))
	for i := range players {
		p := &players[i]
		if !p.admin {
			ordinary = append(ordinary, i)
		}
		if r.IntN(100) < 9 {
			p.perk = standoffPerks[r.IntN(len(standoffPerks))]
		}
		selfAt[i] = -1
		if r.IntN(100) < 5 {
			selfAt[i] = r.IntN(6)
		}
	}
	for pass := range 12 {
		order := r.Perm(len(players))
		shift := 1 + r.IntN(len(players)-1)
		for pos, i := range order {
			p := &players[i]
			if pass >= 6 && p.perk != "арсенал" {
				continue
			}
			j := order[(pos+shift)%len(order)]
			if selfAt[i] == pass {
				j = i
			}
			broken := p.perk == "брак" && pass == 0
			if broken {
				j = i
			}
			chance := standoffAccuracy
			if p.perk == "хмель" {
				chance /= 2
			}
			if players[j].perk == "хмель" && !players[j].admin {
				chance /= 2
			}
			v.fire(i, j, broken || r.IntN(100) < chance, broken, ordinary, r)
		}
	}
	return v
}

func (v *volley) fire(i, j int, hit, broken bool, ordinary []int, r *rand.Rand) {
	p, q := &v.players[i], &v.players[j]
	p.shots++
	s := shot{from: i, aim: j, victim: -1}
	if broken {
		s.accident = "разрыв ствола"
	}
	if hit {
		dest := j
		switch {
		case q.admin:
			q.reflected++
			s.bounce = 1
			dest = -1
			// Only non-admin participants or scenery can absorb a rebound.
			// This also terminates an all-admin round without a retry loop.
			if len(ordinary) > 0 && r.IntN(3) != 0 {
				dest = ordinary[r.IntN(len(ordinary))]
			}
		case q.perk == "отражение" && q.reflected == 0:
			q.reflected++
			s.bounce = 1
			dest = i
			if p.admin {
				p.reflected++
				s.bounce = 2
				dest = -1
			}
		}
		if dest >= 0 {
			target := &v.players[dest]
			switch target.perk {
			case "сюжетная броня":
				s.saved = target.perk
			case "щит", "чемодан", "помощь", "броня":
				s.saved = target.perk
				target.perk = ""
				if s.saved == "броня" {
					target.perk = "щит"
				}
			default:
				s.victim = dest
				target.wounds++
				if dest == i {
					p.self++
				} else {
					p.hits++
				}
			}
			if s.saved != "" {
				s.victim = -1
				s.protected = dest
			}
		}
	}
	v.shots = append(v.shots, s)
}

func (v volley) tally() (wounds, minutes, safe, reflected int) {
	for _, p := range v.players {
		wounds += p.wounds
		minutes += p.minutes
		reflected += p.reflected
		if p.wounds == 0 {
			safe++
		}
	}
	return
}

func (p fighter) outcome() string {
	if p.wounds == 0 {
		return "🍀 " + p.name + " · без ранений"
	}
	mute := "без нового мьюта"
	if p.minutes > 0 {
		mute = fmt.Sprintf("%d мин", p.minutes)
	}
	return fmt.Sprintf("🩸 %s · %d %s · %s", p.name, p.wounds, ruPlural(p.wounds, "рана", "раны", "ран"), mute)
}

func (v volley) awards(host int64) string {
	var lines []string
	best, worst := 0, 0
	for _, p := range v.players {
		best = max(best, p.hits)
		worst = max(worst, p.wounds)
	}
	add := func(label string, match func(fighter) bool) {
		var names []string
		for _, p := range v.players {
			if match(p) {
				names = append(names, p.name)
			}
		}
		if len(names) > 0 {
			more := ""
			if len(names) > 3 {
				more = fmt.Sprintf(" и ещё %d", len(names)-3)
				names = names[:3]
			}
			lines = append(lines, label+" — "+strings.Join(names, ", ")+more)
		}
	}
	if best > 0 {
		add(fmt.Sprintf("🎯 Меткий глаз (%d %s)", best, ruPlural(best, "попадание", "попадания", "попаданий")), func(p fighter) bool { return p.hits == best })
	}

	if worst > 1 {
		add(fmt.Sprintf("🧀 Дуршлаг (%d %s)", worst, ruPlural(worst, "рана", "раны", "ран")), func(p fighter) bool { return p.wounds == worst })
	}
	type pair struct{ a, b int }
	pairs := make(map[pair]bool)
	traitor, karma, duo, lucky := map[int64]bool{}, map[int64]bool{}, map[int64]bool{}, map[int64]int{}
	for _, s := range v.shots {
		if s.saved != "" {
			lucky[v.players[s.protected].id]++
		}
		if s.victim < 0 {
			continue
		}
		a, b := v.players[s.from].id, v.players[s.victim].id
		if s.victim == s.from {
			if s.bounce > 0 {
				karma[a] = true
			}
			continue
		}
		if b == host {
			traitor[a] = true
		}
		if pairs[pair{s.victim, s.from}] {
			duo[a] = true
			duo[b] = true
		}
		pairs[pair{s.from, s.victim}] = true
	}
	add("🤡 Сам себе киллер", func(p fighter) bool { return p.self > 0 && !karma[p.id] })
	add("🪃 Возврат отправителю", func(p fighter) bool { return karma[p.id] })
	add("🧿 Заговорённый", func(p fighter) bool { return lucky[p.id] >= 2 && p.wounds == 0 })
	add("🤝 Взаимность", func(p fighter) bool { return duo[p.id] })
	add("💔 Огонь по организатору", func(p fighter) bool { return traitor[p.id] })
	return strings.Join(lines[:min(5, len(lines))], "\n")
}
