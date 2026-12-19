package main

import (
	"cmp"
	"math"
	"slices"

	"gorm.io/gorm"
)

type wordDay struct {
	Uses, Messages int64
	DayTimestamp   int64
	InPeriod       bool
}

// Call only on a non-empty sorted slice.
func wordMedian(values []float64) float64 {
	n := len(values)
	return (values[(n-1)/2] + values[n/2]) / 2
}

// Both the ranking and the report use the same calibration and daily decisions.
type wordProfile struct {
	total, largestThree, median, limit float64
}

func profileWord(days []wordDay) wordProfile {
	if len(days) == 0 {
		return wordProfile{}
	}
	values := make([]float64, len(days))
	var total float64
	for i, d := range days {
		values[i] = float64(d.Uses)
		total += values[i]
	}
	slices.Sort(values)
	var largestThree float64
	for _, v := range values[max(0, len(values)-3):] {
		largestThree += v
	}

	// With very little history a burst can be the entire sample. Use a
	// conservative fixed allowance only when the other spam signals agree.
	limit := float64(10)
	median := wordMedian(values)
	if len(days) > 3 {
		for i, v := range values {
			values[i] = math.Abs(v - median)
		}
		slices.Sort(values)
		mad := wordMedian(values)
		// Modified Z > 3.5. Require a fourfold jump even if MAD is zero.
		limit = math.Ceil(max(limit, 4*median, median+3.5*mad/0.6745))
	}
	return wordProfile{total: total, largestThree: largestThree, median: median, limit: limit}
}

func (p wordProfile) adjust(d wordDay) (int64, string) {
	uses := float64(d.Uses)
	concentrated := uses >= 0.20*p.total || (p.largestThree >= 0.60*p.total && uses >= 0.05*p.total)
	// Missing historic message totals are not zero-activity days.
	highRate := d.Messages > 0 && uses >= 0.20*float64(d.Messages)
	if d.Messages == 0 {
		highRate = d.Uses >= 1000
	}
	count := d.Uses
	if d.Messages > 0 {
		count = min(count, d.Messages)
	}
	switch {
	case d.Uses >= 50 && concentrated && highRate && uses > p.limit && float64(count) > p.limit:
		return int64(p.limit), "сглажен пик"
	case count < d.Uses:
		return count, "лимит по сообщениям"
	case d.Uses < 50:
		return count, "меньше 50 употреблений"
	case !concentrated:
		return count, "малая доля в истории"
	case !highRate && d.Messages == 0:
		return count, "нет данных о сообщениях, меньше 1000 употреблений"
	case !highRate:
		return count, "меньше 20 на 100 сообщений"
	default:
		return count, "в пределах порога"
	}
}

func scoreWord(days []wordDay) int64 {
	p := profileWord(days)
	var score int64
	for _, d := range days {
		if d.InPeriod {
			count, _ := p.adjust(d)
			score += count
		}
	}
	return score
}

func rankedWords(db *gorm.DB, where string, args []any) ([]statsTopRow, error) {
	return rankWordsBy(db, where, args, func(days []wordDay) (float64, int64) {
		n := scoreWord(days)
		return float64(n), n
	})
}

// A score controls order independently of the count displayed to the user.
type wordScorer func([]wordDay) (score float64, displayed int64)

// An adjusted score cannot exceed the raw total. Start with a small
// candidate set and expand if an unseen word could still enter the top.
// Ties have the same ID ordering in SQL and Go.
func rankWordsBy(db *gorm.DB, where string, args []any, score wordScorer) ([]statsTopRow, error) {
	for size := 32; ; size *= 2 {
		rows, err := wordCandidates(db, where, args, size, score)
		if err != nil {
			return nil, err
		}
		var boundary wordCandidate
		if len(rows) == size {
			boundary = rows[size-1]
		}
		slices.SortFunc(rows, func(a, b wordCandidate) int {
			if a.score != b.score {
				return cmp.Compare(b.score, a.score)
			}
			return cmp.Compare(a.ContextID, b.ContextID)
		})
		if len(rows) < size || rows[9].score > float64(boundary.raw) || (rows[9].score == float64(boundary.raw) && rows[9].ContextID <= boundary.ContextID) {
			top := make([]statsTopRow, min(10, len(rows)))
			for i := range top {
				top[i] = rows[i].statsTopRow
			}
			return top, nil
		}
	}
}

type wordCandidate struct {
	statsTopRow
	raw   int64
	score float64
}

func wordCandidates(db *gorm.DB, where string, args []any, size int, score wordScorer) ([]wordCandidate, error) {
	candidates := db.Table("stats").
		Select("stats.context_id, stats_words.word, SUM(stats.count) AS raw, MIN(day_timestamp) AS first_day, MAX(day_timestamp) AS last_day").
		Joins("JOIN stats_words ON stats_words.id = stats.context_id").
		Where(where, args...).
		Where("LOWER(stats_words.word) NOT IN ?", statsWordsStopList).
		Where("stats_words.word NOT LIKE ? AND stats_words.word NOT LIKE ? AND stats_words.word NOT LIKE ?", "%/%", "%@%", "%.%").
		Group("stats.context_id, stats_words.word").Order("raw DESC, stats.context_id").Limit(size)
	if db.Dialector.Name() == "postgres" {
		candidates = candidates.Where("stats_words.word ~ ?", "[[:alpha:]А-Яа-яЁё]")
	} else {
		candidates = candidates.Where("stats_words.word GLOB ?", "*[A-Za-zА-Яа-яЁё]*")
	}
	// Periods are contiguous. Include other days for calibration only.
	records, err := db.Raw(`
 SELECT c.context_id, c.word, c.raw, s.day_timestamp, s.count, COALESCE(m.messages,0),
        s.day_timestamp BETWEEN c.first_day AND c.last_day
 FROM (?) AS c
 JOIN stats s ON s.stat_type=4 AND s.context_id=c.context_id
 LEFT JOIN (
   SELECT day_timestamp, SUM(count) AS messages FROM stats
   WHERE stat_type=3 GROUP BY day_timestamp
 ) m ON m.day_timestamp=s.day_timestamp
 ORDER BY c.raw DESC, c.context_id, s.day_timestamp`, candidates).Rows()
	if err != nil {
		return nil, err
	}
	defer records.Close()
	var rows []wordCandidate
	var days []wordDay
	finish := func() {
		if len(days) > 0 {
			r := &rows[len(rows)-1]
			r.score, r.Total = score(days)
			days = days[:0]
		}
	}
	for records.Next() {
		var r wordCandidate
		var day wordDay
		if err := records.Scan(&r.ContextID, &r.Word, &r.raw, &day.DayTimestamp, &day.Uses, &day.Messages, &day.InPeriod); err != nil {
			return nil, err
		}
		if len(rows) == 0 || rows[len(rows)-1].ContextID != r.ContextID {
			finish()
			rows = append(rows, r)
		}
		days = append(days, day)
	}
	if err := records.Err(); err != nil {
		return nil, err
	}
	finish()
	return rows, nil
}
