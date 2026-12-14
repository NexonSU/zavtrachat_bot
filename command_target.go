package main

import (
	"errors"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/PaulSonOfLars/gotgbot/v2"
)

var errCommandTarget = errors.New("укажи одного пользователя по @нику, ID, упоминанию или ответом на его сообщение")

func splitCommandWord(s string) (string, string) {
	i := strings.IndexFunc(s, unicode.IsSpace)
	if i < 0 {
		return s, ""
	}
	return s[:i], strings.TrimLeftFunc(s[i:], unicode.IsSpace)
}

// commandTarget consumes exactly the first target and leaves the rest for the
// caller. In particular, a duration is never a fallback user ID.
func commandTarget(msg *gotgbot.Message) (gotgbot.User, string, error) {
	if msg.RichMessage != nil {
		// Flattening a rich message loses the link between a name and a user.
		return gotgbot.User{}, "", errors.New("отправь команду обычным текстом или в подписи к медиа")
	}
	text := msg.GetText()
	_, args := splitCommandWord(text)
	var mention *gotgbot.MessageEntity
	for _, entity := range msg.GetEntities() {
		if entity.Type != "text_mention" {
			continue
		}
		if mention != nil || msg.ReplyToMessage != nil || entity.User == nil || entity.User.Id <= 0 {
			return gotgbot.User{}, "", errCommandTarget
		}
		mention = &entity
	}
	if reply := msg.ReplyToMessage; reply != nil {
		if reply.SenderChat != nil || reply.From == nil || reply.From.Id <= 0 {
			return gotgbot.User{}, "", errors.New("у сообщения нет доступного автора, укажи пользователя явно")
		}
		return *reply.From, strings.TrimSpace(args), nil
	}
	if mention != nil {
		// Telegram offsets and lengths are UTF-16 units. A label can contain
		// whitespace, digits and emoji, but must occupy a whole argument.
		if mention.Offset != int64(betTextUnits(text[:len(text)-len(args)])) || mention.Length <= 0 {
			return gotgbot.User{}, "", errCommandTarget
		}
		label, _ := truncateUTF16(args, int(mention.Length))
		rest := args[len(label):]
		next, _ := utf8.DecodeRuneInString(rest)
		if int64(betTextUnits(label)) != mention.Length || (rest != "" && !unicode.IsSpace(next)) {
			return gotgbot.User{}, "", errCommandTarget
		}
		return *mention.User, strings.TrimSpace(rest), nil
	}
	name, rest := splitCommandWord(args)
	user, err := GetUserFromDB(name)
	if err != nil || user.Id <= 0 {
		return gotgbot.User{}, "", errors.New("пользователь не найден, укажи ID или ответь на его сообщение")
	}
	return user, strings.TrimSpace(rest), nil
}

func FindCommandTarget(msg *gotgbot.Message) (gotgbot.User, error) {
	user, rest, err := commandTarget(msg)
	if rest != "" {
		return gotgbot.User{}, errCommandTarget
	}
	return user, err
}

func restrictionTarget(msg *gotgbot.Message) (gotgbot.User, int64, error) {
	user, rest, err := commandTarget(msg)
	if err != nil {
		return gotgbot.User{}, 0, err
	}
	if rest == "" {
		return user, 86400, nil
	}
	// Leave time for delivery above Telegram's 30-second permanence threshold.
	seconds, err := strconv.ParseInt(rest, 10, 64)
	if err != nil || seconds < 60 || seconds > maxTemporaryRestrictionSeconds {
		return gotgbot.User{}, 0, errors.New("укажи срок в секундах от 60 до 31622400 (366 дней) или пропусти его для ограничения на сутки")
	}
	return user, seconds, nil
}
