package main

import (
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type Get struct {
	Name     string `gorm:"primaryKey"`
	Title    string
	Type     string
	Data     string
	Caption  string
	Creator  int64
	Entities []byte
}

type AntiSpam struct {
	Text string `gorm:"primaryKey"`
	Type string
}

type PidorStats struct {
	Date   time.Time `gorm:"primaryKey"`
	UserID int64
}

type PidorList gotgbot.User

type Duelist struct {
	UserID int64 `gorm:"primaryKey"`
	Deaths int
	Kills  int
}

type Warn struct {
	UserID   int64 `gorm:"primaryKey"`
	Amount   int
	LastWarn time.Time
}

type Nope struct {
	Text string `gorm:"primaryKey"`
}

type Bets struct {
	UserID    int64  `gorm:"primaryKey"`
	Text      string `gorm:"primaryKey"`
	Timestamp int64  `gorm:"primaryKey"`
	// Timestamp remains UTC midnight as a calendar-date key for legacy bets.
	CreatedTimestamp int64 `gorm:"not null;default:0"`
	AuthorName       string
	ReminderSentAt   int64 `gorm:"not null;default:0"`
}

type StatsWords struct {
	ID        int64 `gorm:"primaryKey;autoIncrement"`
	Word      string
	ShortWord string
}

type Stats struct {
	ContextID    int64 `gorm:"primaryKey"`
	StatType     int64 `gorm:"primaryKey"`
	Count        int64
	DayTimestamp int64 `gorm:"primaryKey"`
	LastUpdate   int64 `gorm:"default:1685221200"`
}

type Salvation struct {
	Text string `gorm:"primaryKey"`
	PhraseVariants
}

type Bless struct {
	Text string `gorm:"primaryKey"`
	PhraseVariants
}

func DataBaseInit(dsn string) (gorm.DB, error) {
	database, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: newPerformanceDBLogger(botPerformance, Logger),
	},
	)
	if err != nil {
		return *database, err
	}

	//Create tables, if they not exists in DB
	err = database.AutoMigrate(&gotgbot.User{}, &Get{}, &Warn{}, &PidorStats{}, &PidorList{}, &Duelist{}, &StandoffResult{}, &StandoffHit{}, &Bless{}, &Salvation{}, &UserPhraseGender{}, &Nope{}, &Stats{}, &StatsWords{}, &StatsSticker{}, &Bets{}, &PersonalReminder{}, &MuteEvent{}, &QuoteBudget{}, &SweetBudget{}, &QuoteProtectedIdentity{}, &Birthday{}, &BirthdayDelivery{}, &BirthdayImport{}, &ChatChannelOwner{}, &ChatChannel{}, &ChatChannelImport{})
	if err == nil {
		err = migratePredictions(database)
	}
	if err != nil {
		if pool, poolErr := database.DB(); poolErr == nil {
			pool.Close()
		}
		return *database, err
	}
	if err := importBirthdays(database); err != nil {
		if pool, poolErr := database.DB(); poolErr == nil {
			pool.Close()
		}
		return *database, err
	}
	return *database, nil
}

func GetNope() string {
	var nope Nope
	DB.Model(Nope{}).Order("RANDOM()").First(&nope)
	return nope.Text
}

func GetBless() string {
	return getBlessForGender(false)
}

func getBlessForGender(female bool) string {
	var bless Bless
	DB.Model(Bless{}).Order("RANDOM()").First(&bless)
	return bless.forGender(female, bless.Text, "получает блесс")
}

func GetSalvation() string {
	var salvation Salvation
	DB.Model(Salvation{}).Order("RANDOM()").First(&salvation)
	return salvation.forGender(false, salvation.Text, "")
}
