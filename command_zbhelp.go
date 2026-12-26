package main

import (
	"strings"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

const zbHelpText = `
/quote — публичная цитата без часового лимита; под карточкой указан запросивший её участник.
/sweet — ласковая открытка ответом на сообщение. Общий лимит участников 5 в час, админы без лимита.
<b>ZavtraBot — команды участников</b>
Эту справку видишь только ты. «Ответом» — отправь команду в ответ на нужное сообщение.

<b>Геты — сохранённые тексты и медиа</b>
/get название — получить гет.
/getall — список гетов; поиск: @имя_бота текст.
/set название текст — создать гет; ответом на текст или медиа: /set название. Менять существующий гет может его автор или админ.
/del название — удалить свой гет.

<b>Игры и статистика</b>
/duel, /russianroulette — вызвать на дуэль ответом или указав @ник; второй участник принимает вызов кнопкой.
/mexicanstandoff [название] — минута на сбор, минута на перестрелку. За ранения мьют до 60 минут.
/duelstats — своя статистика дуэлей.
/blessing, /suicide, /isekai — самоблесс: возможны спасение или игровой мут; у админов возможен рикошет.
/blessingtop, /isekaitop — топ блессов.
/pidoreg — записаться в «Пидор Дня».
/pidor — розыгрыш дня; /pidorules — правила.
/pidorme — своя статистика; /pidorstats — за год; /pidorall — за всё время.
/predict — ежегодные прогнозы.
/popularwords — топ с учётом давности, рядом число употреблений за 90 дней.
/stats word слово — формы, динамика по годам и сглаживание в основном чате. Пример: <code>/stats word игра</code>.
/stats вид [day|week] — топ: messages, words, stickers, stickerpacks, likes (reactions), mutes (blessings), mutetime (blesstime), saves. Без периода — за всё время. Пример: <code>/stats messages week</code>.
/mywarns — свои предупреждения.
/bet ДД.ММ.ГГГГ текст — сохранить ставку на будущую дату; бот запомнит дату создания и публично напомнит в день ставки в 12:00 МСК.
/allbets — актуальные ставки; аргумент all — включая старые.
/delbet ДД.ММ.ГГГГ текст — удалить свою ставку.

<b>Каналы участников</b>
/chatchannels — каталог каналов в основном чате. Список видишь только ты.
/addchatchannel @свой_ник ссылка — добавить свой канал.
/delmychatchannel [ссылка] — удалить свой канал. Если канал один, ссылка не нужна.

<b>Дни рождения</b>
/addbirthday ДД.ММ — добавить свой день рождения; /delbirthday — удалить.
/whenyourbirthday @ник — узнать дату; /birthdays — 10 ближайших дней рождения.
Поздравления в основном чате в 10:00 МСК, только для участников чата. Для 29 февраля в невисокосные годы — 28 февраля.

<b>Медиа</b>
/gifid — получить file_id гифки ответом на неё в личке с ботом.
/meow, /mlem — гифка с котиком; /woof — с не-котиком; /meme — мем.
/download, /wget ссылка — скачать видео; /mp3 ссылка — скачать аудио. Можно ответить на сообщение со ссылкой.
/convert формат — ответом на медиа: mp3, ogg, gif, audio, voice, animation.
/invert, /reverse — воспроизвести медиа задом наперёд, ответом на него.
/loop — зациклить гифку; /distort — исказить медиа, ответом на него.
/save, /savetopm, /giveme, /topm — скопировать сообщение в личку, ответом на него. Сначала запусти бота в личке.

<b>Личные напоминания</b>
/remind 2ч — ответом на сообщение; /remind 30м текст — напомнить о тексте.
/remind завтра 19:00 текст или /remind ДД.ММ.ГГГГ ЧЧ:ММ текст — время по Москве.
/remind list — свои напоминания; /remind cancel ID — отменить. Сначала запусти бота в личке.

<b>Действия и полезное</b>
/hug, /bonk — обнять или бонкнуть ответом на сообщение; /slap — дать леща ответом или с @ником.
/me текст — действие от своего имени; /shrug — пожать плечами; /marco — «Поло».
/sed s/старое/новое/ — заменить текст в копии сообщения, ответом на него.
/khaleesi — мемно преобразовать текст, ответом на сообщение.
/advice — совет; /anekdot — анекдот; /releases — ближайшие релизы игр.
/cur — курсы валют; /google текст — ссылка на поиск.
/tldr — подсказка о кнопке пересказа Telegram.
/date — дата сервера; /ping — проверка ответа бота.
/zbhelp — эта справка.`

const zbModeratorHelpText = `<b>ZavtraBot — команды администраторов</b>
Эту справку видишь только ты. Для большинства команд нужны права в списках админов/модераторов бота; одного статуса админа Telegram недостаточно. Справка не расширяет права.
Укажи одного участника упоминанием, @ником, ID или ответом на его сообщение.

<b>Модерация</b>
/mute — запретить писать; /unmute — снять мут.
/ban — забанить; /unban — разбанить; /kick — исключить с возможностью вернуться.
Для /mute и /ban укажи от 60 до 31622400 секунд. По умолчанию срок — сутки. Например, <code>/mute @user 3600</code> или <code>/mute 3600</code> в ответ на сообщение.
/warn — выдать предупреждение; третье приводит к муту на неделю.
/remove — удалить сообщение, на которое отвечаешь.
/muted — кто сейчас замьючен, кем и почему, остаток времени. Только в основном чате; доступ также у админов/владельца Telegram и системного администратора.

<b>Игровые ограничения и возрождения</b>
/kill — пристрелить; /bless — попросить помолчать; /bite — кусь.
/kilobite, /kilomlem, /megabite — усиленные варианты. Бот показывает игровые минуты. Свыше 366 дней мут бессрочный до /revive. При рикошете — одна минута.
/shotgun, /gigabite, /gigakill, /ultrakill — массовый игровой выстрел по недавним участникам.
/megamlem — массовый МЕГАМЛЕМ с чёрным котом.
/revive, /resurrect — возродить участника.
/redemption, /massrevive, /megarevive — возродить недавних участников с ограничениями.

<b>Игра «Пидор Дня»</b>
/pidorlist — список зарегистрированных игроков.
/pidordel — удалить участника из игры.
/pidorremovetoday — сбросить сегодняшний результат розыгрыша.

<b>Фразы и геты</b>
/addbless текст — добавить причину блесса (до 200 символов).
/addsalvation текст — добавить фразу спасения (до 200 символов).
/addnope текст — добавить фразу отказа.
Добавлять фразы можно также командой в ответ на текст. Особые формы задаются как <code>{сел|села}</code>.
/blesslist — просмотр и удаление фраз блесса с подтверждением.
/blesslistfull — все фразы блесса текстом.
/salvationlist — просмотр и удаление фраз спасения с подтверждением.
/salvationlistfull — все фразы спасения текстом.
Просмотр списков фраз работает в личке с ботом.
/setgetowner название — передать гет автору сообщения, на которое отвечаешь. Админы также могут менять и удалять чужие геты.

<b>Служебные</b>
/testbirthday — публичное тестовое поздравление @nakxwest в основном чате; только админам.
/say текст — отправить текст от имени бота.
/getid — сведения о пользователе (в личку).
/debug — JSON сообщения (в личку); /debuguser — сведения об участнике (в личку).
/finduserinmessage — найти участника в сообщении, на которое отвечаешь.
/testrandom — распределение случайных чисел.
/perf [15|60] — производительность, память и очередь медиа; только в личке.
/restart — перезапустить бота.
/predict_public — приглашение к прогнозам.
/predict_admin — управление прогнозами в личке.
/zbadminhelp — эта справка.`

const zbAdminHelpText = zbModeratorHelpText + `

<b>Каналы участников</b>
/delchatchannel ссылка — удалить любой канал из каталога в основном чате.

<b>Игровой род</b>
/genderswap @ник — сменить игровой род участника.
/gendercheck @ник — проверить игровой род участника.
Обе команды работают в основном чате и в личке с ботом.
/importphraseforms — импорт форм фраз. Только в личке ответом на JSON-файл, для админов основного чата и бота.`

func ZBHelp(bot *gotgbot.Bot, ctx *ext.Context) error {
	text := zbHelpText
	if bot.Username != "" {
		text = strings.ReplaceAll(text, "@имя_бота", "@"+bot.Username)
	}
	return sendZBHelp(bot, ctx, text)
}

func ZBAdminHelp(bot *gotgbot.Bot, ctx *ext.Context) error {
	if ctx.EffectiveChat == nil || ctx.EffectiveUser == nil || ctx.EffectiveMessage == nil {
		return nil
	}
	userID := ctx.EffectiveUser.Id
	genderAdmin := canManagePhraseGender(bot, userID)
	if !genderAdmin && !IsAdminOrModer(userID) {
		return sendZBHelp(bot, ctx, "Административная справка доступна только администраторам и модераторам чата.")
	}
	text := zbModeratorHelpText
	if genderAdmin {
		text = zbAdminHelpText
	}
	return sendZBHelp(bot, ctx, text)
}

// A group response, including access denials, is always recipient-specific.
// Delivery errors propagate without retrying as a public message.
func sendZBHelp(bot *gotgbot.Bot, ctx *ext.Context, text string) error {
	if ctx.EffectiveChat == nil || ctx.EffectiveUser == nil || ctx.EffectiveMessage == nil {
		return nil
	}
	opts := &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeHTML}
	switch ctx.EffectiveChat.Type {
	case "private":
	case "group", "supergroup":
		opts.EphemeralMessageParameters = &gotgbot.EphemeralMessageParameters{ReceiverUserId: ctx.EffectiveUser.Id}
	default:
		return nil
	}
	_, err := bot.SendMessage(ctx.EffectiveChat.Id, text, opts)
	return err
}
