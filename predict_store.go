package main

import (
	"cmp"
	"errors"
	"slices"
	"time"
	_ "time/tzdata"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	predDraft = iota
	predOpen
	predClosed
	predPublished
)

var predStates = [...]string{"Черновик", "Активирован", "Голосование закрыто", "Итоги опубликованы"}
var predZone = func() *time.Location {
	z, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		panic(err)
	}
	return z
}()

const predLayout = "02.01.2006 15:04"

func predDate(t int64) string { return time.Unix(t, 0).In(predZone).Format(predLayout) + " МСК" }

type predictionQuestion struct {
	Text, Criterion string
	Options         []string
	Correct         int // one-based, 0 undecided, -1 annulled
}

type predictionReminder struct {
	Due, Sent, Recipient int64
}

// The ordered questionnaire is a single versioned document. Its indices are
// immutable while any answers exist. Once published the entire year is frozen.
type predictionYear struct {
	Year                                    int `gorm:"primaryKey;autoIncrement:false"`
	State                                   int
	Owner, Chat, Thread, CloseAt, PublishAt int64
	Username                                string
	Revision                                int
	Questions                               []predictionQuestion `gorm:"serializer:json"`
	Reminders                               []predictionReminder `gorm:"serializer:json"`
	Invite, Summary, PendingSince           int64
	ResetPending                            bool
	InvitePending, SummaryPending, Refresh  bool
}

type predictionVote struct {
	Year     int   `gorm:"primaryKey;autoIncrement:false"`
	Voter    int64 `gorm:"primaryKey;autoIncrement:false"`
	Question int   `gorm:"primaryKey;autoIncrement:false"`
	Choice   int
	Name     string
}

type predictionDialog struct {
	Admin                 int64 `gorm:"primaryKey;autoIncrement:false"`
	Token, LastMessage    int64
	Year, Revision, Index int
	Step                  string
	Allowed               []string           `gorm:"serializer:json"`
	Item                  predictionQuestion `gorm:"serializer:json"`
}

func migratePredictions(db *gorm.DB) error {
	return db.AutoMigrate(&predictionYear{}, &predictionVote{}, &predictionDialog{})
}

func newPredictionYear(year int, owner, chat int64) predictionYear {
	date := func(month time.Month, day, hour int) int64 {
		return time.Date(year, month, day, hour, 0, 0, 0, predZone).Unix()
	}
	y := predictionYear{Year: year, Owner: owner, Chat: chat, Revision: 1, CloseAt: date(1, 1, 0), PublishAt: date(12, 30, 12)}
	for _, day := range []int{20, 25, 29, 30} {
		hour := 12
		if day == 30 {
			hour = 10
		}
		y.Reminders = append(y.Reminders, predictionReminder{Due: date(12, day, hour)})
	}
	return y
}

var predStale = errors.New("устаревшее действие с прогнозом")

func predLoad(db *gorm.DB, year int, chat int64) (predictionYear, error) {
	var y predictionYear
	err := db.Where("year = ? AND chat = ?", year, chat).First(&y).Error
	return y, err
}

// All writes (including scheduled transitions) lock the same year first.
func predChange(db *gorm.DB, year int, chat int64, fn func(*gorm.DB, *predictionYear) error) error {
	return db.Transaction(func(tx *gorm.DB) error {
		y, err := predLoad(tx.Clauses(clause.Locking{Strength: "UPDATE"}), year, chat)
		if err != nil {
			return err
		}
		if err = fn(tx, &y); err != nil {
			return err
		}
		return tx.Select("*").Updates(&y).Error
	})
}
func (y predictionYear) active(now int64) bool {
	return y.State == predOpen && now < y.CloseAt && !y.InvitePending
}
func (y predictionYear) privateTest() bool {
	return y.Invite == 0 && !y.InvitePending && y.State <= predOpen
}
func (y predictionYear) unresolved() int {
	n := 0
	for _, q := range y.Questions {
		if q.Correct == 0 {
			n++
		}
	}
	return n
}
func predHasVotes(tx *gorm.DB, year int) (bool, error) {
	var n int64
	err := tx.Model(&predictionVote{}).Where("year = ?", year).Count(&n).Error
	return n != 0, err
}
func predReset(tx *gorm.DB, y *predictionYear) error {
	if !y.privateTest() {
		return predStale
	}
	y.Revision++
	return tx.Where("year = ?", y.Year).Delete(&predictionVote{}).Error
}
func predVotes(db *gorm.DB, year int, id int64) ([]predictionVote, error) {
	var votes []predictionVote
	query := db.Where("year = ?", year)
	if id != 0 {
		query = query.Where("voter = ?", id)
	}
	err := query.Order("voter, question").Find(&votes).Error
	return votes, err
}

func predAnswer(db *gorm.DB, chat int64, v predictionVote, rev int) error {
	return db.Transaction(func(tx *gorm.DB) error {
		y, err := predLoad(tx.Clauses(clause.Locking{Strength: "UPDATE"}), v.Year, chat)
		if err != nil {
			return err
		}
		if !y.active(time.Now().Unix()) || rev != y.Revision || v.Voter <= 0 || v.Question < 0 || v.Question >= len(y.Questions) || v.Choice < 1 || v.Choice > len(y.Questions[v.Question].Options) {
			return predStale
		}
		votes, err := predVotes(tx, v.Year, v.Voter)
		if err != nil {
			return err
		}
		if len(votes) != v.Question {
			return predStale
		}
		return tx.Create(&v).Error
	})
}

type predPlayer struct {
	ID          int64
	Name        string
	Choices     []int
	Score, Rank int
}
type predReport struct {
	Players                            []*predPlayer
	ByID                               map[int64]*predPlayer
	Counts                             [][]int
	Total, Complete, Correct, Annulled int
	Rare, Common                       int
}

func predScore(y predictionYear, votes []predictionVote) predReport {
	r := predReport{ByID: map[int64]*predPlayer{}, Rare: -1, Common: -1}
	for _, q := range y.Questions {
		r.Counts = append(r.Counts, make([]int, len(q.Options)))
		if q.Correct > 0 {
			r.Total++
		} else if q.Correct < 0 {
			r.Annulled++
		}
	}
	for _, v := range votes {
		p := r.ByID[v.Voter]
		if p == nil {
			p = &predPlayer{ID: v.Voter, Name: v.Name, Choices: make([]int, len(y.Questions))}
			r.ByID[v.Voter] = p
			r.Players = append(r.Players, p)
		}
		if v.Question < 0 || v.Question >= len(y.Questions) || v.Choice < 1 || v.Choice > len(r.Counts[v.Question]) {
			continue
		}
		p.Choices[v.Question] = v.Choice
		r.Counts[v.Question][v.Choice-1]++
		if v.Choice == y.Questions[v.Question].Correct {
			p.Score++
			r.Correct++
		}
		if v.Question == len(y.Questions)-1 {
			r.Complete++
		}
	}
	slices.SortFunc(r.Players, func(a, b *predPlayer) int {
		if a.Score != b.Score {
			return b.Score - a.Score
		}
		return cmp.Compare(a.ID, b.ID)
	})
	for i, p := range r.Players {
		p.Rank = i + 1
		if i > 0 && r.Players[i-1].Score == p.Score {
			p.Rank = r.Players[i-1].Rank
		}
	}
	for i, q := range y.Questions {
		if q.Correct <= 0 {
			continue
		}
		if r.Rare < 0 || r.hits(y, i) < r.hits(y, r.Rare) {
			r.Rare = i
		}
		if r.Common < 0 || r.hits(y, i) > r.hits(y, r.Common) {
			r.Common = i
		}
	}
	return r
}
func (r predReport) hits(y predictionYear, i int) int { return r.Counts[i][y.Questions[i].Correct-1] }
