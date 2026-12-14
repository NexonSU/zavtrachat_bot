package main

// User names, mentions, the admin lists and the user lookup by mention, reply, username or id.

import (
	"errors"
	"fmt"
	"html"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"gorm.io/gorm"
)

func UserFullName(user *gotgbot.User) string {
	fullname := user.FirstName
	if user.LastName != "" {
		fullname = fmt.Sprintf("%v %v", user.FirstName, user.LastName)
	}
	return fullname
}

func UserName(user *gotgbot.User) string {
	username := user.Username
	if user.Username == "" {
		username = UserFullName(user)
	}
	return username
}

func MentionUser(user *gotgbot.User) string {
	return fmt.Sprintf("<a href=\"tg://user?id=%v\">%v</a>", user.Id, html.EscapeString(UserFullName(user)))
}

func IsAdmin(userid int64) bool {
	return slices.Contains(Config.Admins, userid)
}

func IsAdminOrModer(userid int64) bool {
	if slices.Contains(Config.Admins, userid) {
		return true
	}
	return slices.Contains(Config.Moders, userid)
}

func RestrictionTimeMessage(seconds int64) string {
	var message = ""
	if seconds-30 > time.Now().Unix() {
		message = fmt.Sprintf(" до %v", time.Unix(seconds, 0).Format("02.01.2006 15:04:05"))
	}
	return message
}

func mentionedOrRepliedUser(message gotgbot.Message) (gotgbot.User, bool) {
	for _, entity := range message.Entities {
		if entity.Type == "text_mention" && entity.User != nil {
			return *entity.User, true
		}
	}
	if message.ReplyToMessage != nil && message.ReplyToMessage.From != nil {
		return *message.ReplyToMessage.From, true
	}
	return gotgbot.User{}, false
}

func FindUserInMessage(message gotgbot.Message) (gotgbot.User, error) {
	if user, ok := mentionedOrRepliedUser(message); ok {
		return user, nil
	}
	var user gotgbot.User
	var err error
	for arg := range strings.SplitSeq(message.Text, " ") {
		user, err = GetUserFromDB(arg)
		if err == nil {
			return user, nil
		}
	}
	return user, fmt.Errorf("пользователь не найден в сообщении")
}

func GetUserFromDB(findstring string) (gotgbot.User, error) {
	var user gotgbot.User
	if name, ok := strings.CutPrefix(findstring, "@"); ok {
		if name == "" {
			return user, errors.New("пользователь не найден")
		}
		// A reassigned username can still be cached on the previous owner.
		var matches []gotgbot.User
		if err := DB.Where("lower(username) = ?", strings.ToLower(name)).Limit(2).Find(&matches).Error; err != nil {
			return user, err
		}
		if len(matches) == 0 {
			// Callers such as /whenyourbirthday may have imported records
			// for a user who has not appeared in the chat yet.
			return user, gorm.ErrRecordNotFound
		}
		if len(matches) > 1 {
			return user, errors.New("не удалось однозначно определить пользователя по нику")
		}
		return matches[0], nil
	}
	id, err := strconv.ParseInt(findstring, 10, 64)
	if err != nil || id <= 0 {
		return user, errors.New("пользователь не найден")
	}
	err = DB.First(&user, id).Error
	return user, err
}
