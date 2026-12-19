package main

import (
	"fmt"
	"testing"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestWordSpikeScoring(t *testing.T) {
	for _, tc := range []struct {
		name           string
		counts         []int64
		messages, want int64
	}{
		{"regular", []int64{42, 38, 51, 47, 39, 45, 48}, 1200, 310},
		{"discussion", []int64{12, 18, 15, 140, 21, 17, 14}, 1200, 237},
		{"single burst", []int64{1, 2, 58000, 1}, 1200, 14},
		{"three bursts", []int64{1, 1, 1, 1, 500, 500, 500}, 1200, 34},
		{"zero MAD", []int64{8, 8, 8, 8, 800}, 1200, 64},
		{"sparse", []int64{58000}, 1200, 10},
		{"missing activity", []int64{150}, 0, 150},
		{"extreme missing activity", []int64{58000}, 0, 10},
		{"message cap", []int64{45}, 15, 15},
		{"ordinary high rate", []int64{90, 92, 95, 98, 100}, 200, 475},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var days []wordDay
			for _, n := range tc.counts {
				days = append(days, wordDay{Uses: n, Messages: tc.messages, InPeriod: true})
			}
			if got := scoreWord(days); got != tc.want {
				t.Fatalf("got %d want %d", got, tc.want)
			}
		})
	}
}

func TestWordSpikeRanking(t *testing.T) {
	setupTestEnv(t)
	checkWordSpikeRanking(t, &DB)
}
func TestWordSpikeRankingPostgres(t *testing.T) {
	setupTestEnv(t)
	db, err := gorm.Open(postgres.Open(isolatedPostgresDSN(t)), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	closeTestDB(t, db)
	if err := db.AutoMigrate(&Stats{}, &StatsWords{}); err != nil {
		t.Fatal(err)
	}
	checkWordSpikeRanking(t, db)
}

func checkWordSpikeRanking(t *testing.T, db *gorm.DB) {
	t.Helper()
	today := GetStartOfDay()
	var words []StatsWords
	counters := []Stats{{StatType: 3, ContextID: 123, DayTimestamp: today, Count: 1200}}
	// Bury every legitimate leader below the initial candidate window.
	for id := int64(1); id <= 42; id++ {
		w := fmt.Sprintf("word%d", id)
		words = append(words, StatsWords{ID: id, Word: w, ShortWord: w})
		n := int64(58000)
		if id > 32 {
			n = 90 - id
		}
		counters = append(counters, Stats{StatType: 4, ContextID: id, DayTimestamp: today, Count: n})
	}
	// History outside the selected period calibrates the limit (4 * 8).
	for _, age := range []int64{1, 8, 9, 10} {
		counters = append(counters, Stats{StatType: 4, ContextID: 1, DayTimestamp: today - age*86400, Count: 8})
	}
	if err := db.Create(&words).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&counters).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		where        string
		args         []any
		first, total int64
	}{
		{"stat_type = ? AND day_timestamp = ?", []any{4, today}, 33, 57},
		{"stat_type = ? AND day_timestamp >= ?", []any{4, today - 6*86400}, 33, 57},
		{"stat_type = ?", []any{4}, 1, 64},
	} {
		top, err := rankedWords(db, tc.where, tc.args)
		if err != nil {
			t.Fatal(err)
		}
		if len(top) != 10 || top[0].ContextID != tc.first || top[0].Total != tc.total {
			t.Fatalf("%s: %+v", tc.where, top)
		}
	}
	var raw Stats
	if err := db.Where("stat_type=4 AND context_id=1 AND day_timestamp=?", today).First(&raw).Error; err != nil || raw.Count != 58000 {
		t.Fatalf("raw history changed: %+v, %v", raw, err)
	}
}
