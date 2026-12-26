package main

import (
	"context"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"net/url"
	"os/signal"
	"sort"
	"sync"
	"syscall"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers/filters/callbackquery"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers/filters/message"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers/filters/reaction"
	"gorm.io/gorm"
)

type commandList struct {
	command  gotgbot.BotCommand
	response handlers.Response
}

var Config *Configuration
var DB gorm.DB
var HTTPClientProxy func(*http.Request) (*url.URL, error)
var Bot *gotgbot.Bot
var BotDispatcher *ext.Dispatcher
var BotUpdater *ext.Updater
var Logger *slog.Logger

// commandListConfig is the command menu of the bot: the name Telegram shows in
// the chat and the handler behind it. It is a function and not a literal in
// main, so the menu can be checked without starting the bot.
func commandListConfig() []commandList {
	return []commandList{
		{gotgbot.BotCommand{Command: "addbirthday", Description: "добавить свой день рождения: ДД.ММ", IsEphemeral: true}, AddBirthday},
		{gotgbot.BotCommand{Command: "delbirthday", Description: "удалить свой день рождения", IsEphemeral: true}, DelBirthday},
		{gotgbot.BotCommand{Command: "whenyourbirthday", Description: "день рождения участника: @ник", IsEphemeral: true}, WhenYourBirthday},
		{gotgbot.BotCommand{Command: "birthdays", Description: "10 ближайших дней рождения", IsEphemeral: true}, Birthdays},
		{gotgbot.BotCommand{Command: "testbirthday", Description: "тест поздравления @nakxwest", IsEphemeral: true}, TestBirthday},
		{gotgbot.BotCommand{Command: "zbhelp", Description: "справка по командам участников", IsEphemeral: true}, ZBHelp},
		{gotgbot.BotCommand{Command: "zbadminhelp", Description: "справка по командам администраторов", IsEphemeral: true}, ZBAdminHelp},
		{gotgbot.BotCommand{Command: "chatchannels", Description: "каталог каналов участников чата", IsEphemeral: true}, ChatChannels},
		{gotgbot.BotCommand{Command: "addchatchannel", Description: "добавить свой канал: @ник ссылка", IsEphemeral: true}, AddChatChannel},
		{gotgbot.BotCommand{Command: "delmychatchannel", Description: "удалить свой канал: [ссылка]", IsEphemeral: true}, DelMyChatChannel},
		{gotgbot.BotCommand{Command: "delchatchannel", Description: "удалить любой канал из каталога: ссылка", IsEphemeral: true}, DelChatChannel},
		{gotgbot.BotCommand{Command: "releases", Description: "список релизов", IsEphemeral: true}, Releases},
		{gotgbot.BotCommand{Command: "russianroulette", Description: "вызвать на дуэль кого-нибудь", IsEphemeral: true}, Request},
		{gotgbot.BotCommand{Command: "save", Description: "сохранить пост в личку", IsEphemeral: true}, SaveToPM},
		{gotgbot.BotCommand{Command: "savetopm", Description: "сохранить пост в личку", IsEphemeral: true}, SaveToPM},
		{gotgbot.BotCommand{Command: "sed", Description: "заменить текст типо как в sed", IsEphemeral: true}, Sed},
		{gotgbot.BotCommand{Command: "khaleesi", Description: "заменить текст типо как кхалиси мем", IsEphemeral: true}, Khaleesi},
		{gotgbot.BotCommand{Command: "set", Description: "сохранить гет", IsEphemeral: true}, Set},
		{gotgbot.BotCommand{Command: "shrug", Description: "¯\\_(ツ)_/¯", IsEphemeral: true}, Shrug},
		{gotgbot.BotCommand{Command: "predict", Description: "ежегодные прогнозы и архив", IsEphemeral: true}, predictCommand},
		{gotgbot.BotCommand{Command: "predict_public", Description: "опубликовать приглашение к прогнозам", IsEphemeral: true}, predictPublicCommand},
		{gotgbot.BotCommand{Command: "predict_admin", Description: "управление прогнозами в личке"}, predictAdminCommand},
		{gotgbot.BotCommand{Command: "popularwords", Description: "популярные слова с учётом давности и частотой за 90 дней", IsEphemeral: true}, PopularWords},
		{gotgbot.BotCommand{Command: "stats", Description: "топы чата (likes, mutes, mutetime, messages, words, saves, stickers, stickerpacks) и отчёт по слову (word)", IsEphemeral: true}, StatsTop},
		{gotgbot.BotCommand{Command: "get", Description: "получить гет", IsEphemeral: true}, GetGet},
		{gotgbot.BotCommand{Command: "getall", Description: "получить список гетов", IsEphemeral: true}, Getall},
		{gotgbot.BotCommand{Command: "giveme", Description: "сохранить пост в личку", IsEphemeral: true}, SaveToPM},
		{gotgbot.BotCommand{Command: "google", Description: "загуглить что-нибудь", IsEphemeral: true}, Google},
		{gotgbot.BotCommand{Command: "quote", Description: "карточка с цитатой из сообщения", IsEphemeral: false}, Quote},
		{gotgbot.BotCommand{Command: "sweet", Description: "ласковая открытка в ответ на сообщение"}, Sweet},
		{gotgbot.BotCommand{Command: "hug", Description: "обнять кого-нибудь", IsEphemeral: true}, Hug},
		{gotgbot.BotCommand{Command: "isekai", Description: "попасть в исекай", IsEphemeral: true}, Blessing},
		{gotgbot.BotCommand{Command: "isekaitop", Description: "топ исекая чата", IsEphemeral: true}, BlessingTop},
		{gotgbot.BotCommand{Command: "marco", Description: "поло", IsEphemeral: true}, Marco},
		// {gotgbot.BotCommand{Command: "ai", Description: "причина твоей переплаты за оперативу", IsEphemeral: false}, AI},
		// {gotgbot.BotCommand{Command: "restartai", Description: "перезапуск причины переплаты за оперативу", IsEphemeral: true}, RestartAI},
		// {gotgbot.BotCommand{Command: "setaisystem", Description: "сменить системный промпт причины переплаты за оперативу", IsEphemeral: true}, SetAISystem},
		{gotgbot.BotCommand{Command: "date", Description: "вернуть дату и время сервера", IsEphemeral: true}, Date},
		{gotgbot.BotCommand{Command: "me", Description: "аналог команды /me из IRC (/me пошел спать)", IsEphemeral: true}, Me},
		{gotgbot.BotCommand{Command: "mp3", Description: "скачать музыку по ссылке", IsEphemeral: true}, Mp3},
		{gotgbot.BotCommand{Command: "meme", Description: "получить мем", IsEphemeral: true}, Meme},
		{gotgbot.BotCommand{Command: "redemption", Description: "возродить всех недавних юзеров", IsEphemeral: true}, Redemption},
		{gotgbot.BotCommand{Command: "massrevive", Description: "возродить всех недавних юзеров", IsEphemeral: true}, Redemption},
		{gotgbot.BotCommand{Command: "megarevive", Description: "возродить всех недавних юзеров", IsEphemeral: true}, Redemption},
		{gotgbot.BotCommand{Command: "meow", Description: "получить гифку с котиком", IsEphemeral: true}, Meow},
		{gotgbot.BotCommand{Command: "woof", Description: "получить гифку с не котиком", IsEphemeral: true}, Woof},
		{gotgbot.BotCommand{Command: "mlem", Description: "получить гифку с котиком", IsEphemeral: true}, Meow},
		{gotgbot.BotCommand{Command: "mywarns", Description: "посмотреть количество своих предупреждений", IsEphemeral: true}, Mywarns},
		{gotgbot.BotCommand{Command: "pidor", Description: "запустить игру \"Пидор Дня!\"", IsEphemeral: true}, Pidor},
		{gotgbot.BotCommand{Command: "pidorall", Description: "статистика \"Пидор Дня!\" за всё время", IsEphemeral: true}, Pidorall},
		{gotgbot.BotCommand{Command: "pidoreg", Description: "зарегистрироваться в \"Пидор Дня!\"", IsEphemeral: true}, Pidoreg},
		{gotgbot.BotCommand{Command: "pidorme", Description: "личная статистика \"Пидор Дня!\"", IsEphemeral: true}, Pidorme},
		{gotgbot.BotCommand{Command: "pidorstats", Description: "статистика \"Пидор Дня!\" за год", IsEphemeral: true}, Pidorstats},
		{gotgbot.BotCommand{Command: "pidorules", Description: "правила \"Пидор Дня!\"", IsEphemeral: true}, Pidorules},
		{gotgbot.BotCommand{Command: "anekdot", Description: "получить рандомный анекдот с anekdot.ru", IsEphemeral: true}, Anekdot},
		{gotgbot.BotCommand{Command: "blessing", Description: "устроиться в роскомнадзор", IsEphemeral: true}, Blessing},
		{gotgbot.BotCommand{Command: "blessingtop", Description: "топ роскомнадзоров чата", IsEphemeral: true}, BlessingTop},
		{gotgbot.BotCommand{Command: "bonk", Description: "бонкнуть кого-нибудь", IsEphemeral: true}, Bonk},
		{gotgbot.BotCommand{Command: "finduserinmessage", Description: "найти юзера в сообщении", IsEphemeral: true}, FindUserInMessageTest},
		{gotgbot.BotCommand{Command: "cur", Description: "посмотреть курс валют", IsEphemeral: false}, Cur},
		{gotgbot.BotCommand{Command: "del", Description: "удалить гет", IsEphemeral: true}, Del},
		{gotgbot.BotCommand{Command: "distort", Description: "переебать медиа", IsEphemeral: true}, Distort},
		{gotgbot.BotCommand{Command: "invert", Description: "инвертировать медиа", IsEphemeral: true}, Invert},
		{gotgbot.BotCommand{Command: "reverse", Description: "инвертировать медиа", IsEphemeral: true}, Invert},
		{gotgbot.BotCommand{Command: "loop", Description: "залупить гифку", IsEphemeral: true}, Loop},
		{gotgbot.BotCommand{Command: "mexicanstandoff", Description: "мексиканская дуэль для всех желающих", IsEphemeral: true}, MexicanStandoff},
		{gotgbot.BotCommand{Command: "duel", Description: "вызвать на дуэль кого-нибудь", IsEphemeral: true}, Request},
		{gotgbot.BotCommand{Command: "duelstats", Description: "посмотреть свою статистику дуэли", IsEphemeral: true}, Duelstats},
		{gotgbot.BotCommand{Command: "ping", Description: "понг", IsEphemeral: true}, Ping},
		{gotgbot.BotCommand{Command: "tldr", Description: "получить от яндекса пересказ по ссылке", IsEphemeral: true}, TLDR},
		{gotgbot.BotCommand{Command: "slap", Description: "дать леща кому-нибудь", IsEphemeral: true}, Slap},
		{gotgbot.BotCommand{Command: "suicide", Description: "устроиться в роскомнадзор", IsEphemeral: true}, Blessing},
		{gotgbot.BotCommand{Command: "topm", Description: "сохранить пост в личку", IsEphemeral: true}, SaveToPM},
		{gotgbot.BotCommand{Command: "advice", Description: "получить совет", IsEphemeral: true}, Advice},
		{gotgbot.BotCommand{Command: "remind", Description: "напомнить в личку: 2ч или завтра 19:00", IsEphemeral: true}, Remind},
		{gotgbot.BotCommand{Command: "bet", Description: "поставить ставку", IsEphemeral: true}, Bet},
		{gotgbot.BotCommand{Command: "allbets", Description: "список актуальных ставок", IsEphemeral: true}, AllBets},
		{gotgbot.BotCommand{Command: "delbet", Description: "удалить ставку", IsEphemeral: true}, DelBet},
		{gotgbot.BotCommand{Command: "convert", Description: "конвертировать файл, доп.параметры: mp3,ogg,gif,audio,voice,animation", IsEphemeral: true}, Convert},
		{gotgbot.BotCommand{Command: "download", Description: "скачать файл", IsEphemeral: true}, Download},
		{gotgbot.BotCommand{Command: "wget", Description: "скачать файл", IsEphemeral: true}, Download},
		{gotgbot.BotCommand{Command: "gifid", Description: "получить file_id гифки ответом на неё"}, GifID},
		{gotgbot.BotCommand{Command: "getid", Description: "получить ID юзера", IsEphemeral: true}, Getid},
		{gotgbot.BotCommand{Command: "kick", Description: "кикнуть кого-нибудь", IsEphemeral: true}, Kick},
		{gotgbot.BotCommand{Command: "gigabite", Description: "укусить чат", IsEphemeral: true}, Shotgun},
		{gotgbot.BotCommand{Command: "gigakill", Description: "выстрелить из шотгана", IsEphemeral: true}, Shotgun},
		{gotgbot.BotCommand{Command: "ultrakill", Description: "выстрелить из ультрашотгана", IsEphemeral: true}, Shotgun},
		{gotgbot.BotCommand{Command: "shotgun", Description: "выстрелить из шотгана", IsEphemeral: true}, Shotgun},
		{gotgbot.BotCommand{Command: "bite", Description: "укусить кого-нибудь", IsEphemeral: true}, Kill},
		{gotgbot.BotCommand{Command: "kilobite", Description: "сильно укусить кого-нибудь", IsEphemeral: true}, Kill},
		{gotgbot.BotCommand{Command: "kilomlem", Description: "сильно укусить кого-нибудь", IsEphemeral: true}, Kill},
		{gotgbot.BotCommand{Command: "megabite", Description: "очень сильно укусить кого-нибудь", IsEphemeral: true}, Kill},
		{gotgbot.BotCommand{Command: "megamlem", Description: "совершить МЕГАМЛЕМ по чату", IsEphemeral: true}, Shotgun},
		{gotgbot.BotCommand{Command: "kill", Description: "пристрелить кого-нибудь", IsEphemeral: true}, Kill},
		{gotgbot.BotCommand{Command: "muted", Description: "Кто сейчас замьючен", IsEphemeral: true}, Muted},
		{gotgbot.BotCommand{Command: "mute", Description: "заглушить кого-нибудь", IsEphemeral: true}, Mute},
		{gotgbot.BotCommand{Command: "pidordel", Description: "удалить игрока из \"Пидор Дня!\"", IsEphemeral: true}, Pidordel},
		{gotgbot.BotCommand{Command: "pidorremovetoday", Description: "удалить сегодняшнего \"Пидор Дня!\"", IsEphemeral: true}, PidorRemoveToday},
		{gotgbot.BotCommand{Command: "pidorlist", Description: "список всех игроков \"Пидор Дня!\"", IsEphemeral: true}, Pidorlist},
		{gotgbot.BotCommand{Command: "restart", Description: "перезапуск бота", IsEphemeral: true}, Restart},
		{gotgbot.BotCommand{Command: "resurrect", Description: "возродить кого-нибудь", IsEphemeral: true}, Revive},
		{gotgbot.BotCommand{Command: "revive", Description: "возродить кого-нибудь", IsEphemeral: true}, Revive},
		{gotgbot.BotCommand{Command: "genderswap", Description: "сменить игровой род участника", IsEphemeral: true}, GenderSwap},
		{gotgbot.BotCommand{Command: "importphraseforms", Description: "загрузить формы игровых фраз в личке"}, ImportPhraseForms},
		{gotgbot.BotCommand{Command: "gendercheck", Description: "проверить игровой род участника", IsEphemeral: true}, GenderCheck},
		{gotgbot.BotCommand{Command: "addsalvation", Description: "добавить фразу спасения", IsEphemeral: true}, AddSalvation},
		{gotgbot.BotCommand{Command: "salvationlist", Description: "управление фразами спасения в личке"}, SalvationList},
		{gotgbot.BotCommand{Command: "salvationlistfull", Description: "все фразы спасения текстом в личке"}, SalvationListFull},
		{gotgbot.BotCommand{Command: "addbless", Description: "добавить причину блесса", IsEphemeral: true}, AddBless},
		{gotgbot.BotCommand{Command: "perf", Description: "производительность бота в личке"}, Perf},
		{gotgbot.BotCommand{Command: "blesslistfull", Description: "все фразы блесса текстом в личке"}, BlessListFull},
		{gotgbot.BotCommand{Command: "blesslist", Description: "управление фразами блесса в личке"}, BlessList},
		{gotgbot.BotCommand{Command: "addnope", Description: "добавить сообщение отказа по кнопке", IsEphemeral: true}, AddNope},
		{gotgbot.BotCommand{Command: "ban", Description: "забанить кого-нибудь", IsEphemeral: true}, Ban},
		{gotgbot.BotCommand{Command: "bless", Description: "попросить помолчать кого-нибудь", IsEphemeral: true}, Kill},
		{gotgbot.BotCommand{Command: "debug", Description: "получить сообщение в виде JSON", IsEphemeral: true}, Debug},
		{gotgbot.BotCommand{Command: "debuguser", Description: "получить сообщение в виде JSON", IsEphemeral: true}, DebugUser},
		{gotgbot.BotCommand{Command: "say", Description: "заставить бота сказать что-нибудь", IsEphemeral: true}, Say},
		{gotgbot.BotCommand{Command: "setgetowner", Description: "задать владельца гета", IsEphemeral: true}, SetGetOwner},
		{gotgbot.BotCommand{Command: "unban", Description: "разбанить кого-нибудь", IsEphemeral: true}, Unban},
		{gotgbot.BotCommand{Command: "unmute", Description: "разглушить кого-нибудь", IsEphemeral: true}, Unmute},
		{gotgbot.BotCommand{Command: "warn", Description: "предупредить кого-нибудь", IsEphemeral: true}, WarnUser},
		{gotgbot.BotCommand{Command: "testrandom", Description: "протестировать рандом бота", IsEphemeral: true}, TestRandom},
		{gotgbot.BotCommand{Command: "remove", Description: "удалить сообщение", IsEphemeral: true}, RemoveReplyMessage},
	}
}

// Telegram uses the administrator menu in place of the group menu for admins.
// Menu visibility is independent of handler registration and permission checks.
func commandMenus(commands []commandList) (group, private, admin []gotgbot.BotCommand) {
	for _, entry := range commands {
		switch entry.command.Command {
		case "predict_admin", "predict_public", "addnope", "date", "giveme", "importphraseforms", "testbirthday", "testrandom":
			// These commands remain callable without a Telegram menu slot.
			continue
		case "anekdot", "isekai", "isekaitop", "meow", "pidorremovetoday", "ping", "woof":
			group = append(group, entry.command)
			continue
		case "salvationlist", "salvationlistfull", "blesslistfull", "blesslist", "perf", "gifid":
			private = append(private, entry.command)
			continue
		case "addbless", "ban", "bite", "bless", "debug", "debuguser", "delchatchannel", "finduserinmessage",
			"gendercheck", "genderswap", "gigabite", "gigakill", "kick", "kill",
			"kilobite", "kilomlem", "massrevive", "megabite", "megamlem", "megarevive",
			"mute", "muted", "redemption", "remove", "restart", "resurrect", "revive",
			"shotgun", "ultrakill", "warn", "zbadminhelp":
			admin = append(admin, entry.command)
			continue
		case "remind", "zbhelp", "sweet", "addbirthday", "delbirthday", "whenyourbirthday", "birthdays":
			private = append(private, entry.command)
		}
		group = append(group, entry.command)
		admin = append(admin, entry.command)
	}
	sort.Slice(group, func(i, j int) bool { return group[i].Command < group[j].Command })
	sort.Slice(admin, func(i, j int) bool { return admin[i].Command < admin[j].Command })
	return group, private, admin
}

// Shared by startup and dispatcher integration tests.
func registerBotHandlers(dispatcher *ext.Dispatcher) {
	for _, entry := range commandListConfig() {
		dispatcher.AddHandler(handlers.NewCommand(entry.command.Command, measureHandler("/"+entry.command.Command, entry.response)))
	}
	//non-command handles
	dispatcher.AddHandler(handlers.NewCallback(callbackquery.Prefix("pd:"), measureHandler("callback:predict", predictCallback)))
	dispatcher.AddHandler(handlers.NewChatMember(nil, measureHandler("event:mute_member", OnMuteChatMember)))
	dispatcher.AddHandler(handlers.NewCallback(callbackquery.Prefix("ms:"), measureHandler("callback:standoff", StandoffCallback)))
	dispatcher.AddHandler(handlers.NewCallback(callbackquery.Prefix(mutedPrefix), measureHandler("callback:muted", MutedCallback)))
	dispatcher.AddHandler(handlers.NewCallback(callbackquery.Equal("russianroulette_accept"), measureHandler("callback:roulette_accept", Accept)))
	dispatcher.AddHandler(handlers.NewCallback(callbackquery.Equal("russianroulette_deny"), measureHandler("callback:roulette_deny", Deny)))
	dispatcher.AddHandler(handlers.NewCallback(callbackquery.Prefix(salvationListPrefix), measureHandler("callback:salvationlist", SalvationListCallback)))
	dispatcher.AddHandler(handlers.NewCallback(callbackquery.Prefix(blessListPrefix), measureHandler("callback:blesslist", BlessListCallback)))
	dispatcher.AddHandler(handlers.Message{Response: measureHandler("event:reserve", RemoveJoinMessageAndJoinUser), Filter: message.ChatID(Config.ReserveChat)})
	dispatcher.AddHandler(handlers.Message{AllowChannel: true, Response: measureHandler("event:channel", ForwardChannelPost), Filter: message.ChatID(Config.Channel)})
	dispatcher.AddHandler(handlers.NewMessage(nil, measureHandler("event:message", OnText)))
	dispatcher.AddHandler(handlers.NewInlineQuery(nil, measureHandler("event:inline", GetInline)))
	dispatcher.AddHandler(handlers.NewReaction(reaction.ChatID(Config.Chat), measureHandler("event:reaction", OnReaction)))

}

func main() {
	slog.SetLogLoggerLevel(slog.LevelDebug)
	Logger = newRedactingLogger(slog.Default().Handler())
	slog.Info("init: config")
	err := ConfigInit()
	if err != nil {
		slog.Error(fmt.Sprintf("config init failed: %s", err))
		panic(fmt.Errorf("config init failed: %s", err))
	}
	slog.Info("init: database")
	DB, err = DataBaseInit(Config.DSN)
	if err != nil {
		slog.Error(fmt.Sprintf("database init failed: %s", err))
		panic(fmt.Errorf("database init failed: %s", err))
	}
	seedPath, err := chatChannelSeedPath(Config.ChatChannelsSeedFile)
	if err != nil {
		panic(fmt.Errorf("chat channels seed file: %w", err))
	}
	if err := importChatChannels(&DB, seedPath); err != nil {
		panic(fmt.Errorf("chat channels import failed: %w", err))
	}
	if seedPath != "" {
		slog.Info("init: chat channels seed ready")
	}
	slog.Info("init: bot")
	err = BotInit()
	if err != nil {
		slog.Error(fmt.Sprintf("bot init failed: %s", err))
		panic(fmt.Errorf("bot init failed: %s", err))
	}
	// slog.Info("init: ai")
	// err = AiInit()
	// if err != nil {
	// 	slog.Error(fmt.Sprintf("ai init failed: %s", err))
	// 	fmt.Printf("ai init failed: %s", err)
	// }
	commandList := commandListConfig()

	Bot.DeleteMyCommands(&gotgbot.DeleteMyCommandsOpts{Scope: gotgbot.BotCommandScopeAllPrivateChats{}})
	Bot.DeleteMyCommands(&gotgbot.DeleteMyCommandsOpts{Scope: gotgbot.BotCommandScopeAllGroupChats{}})
	Bot.DeleteMyCommands(&gotgbot.DeleteMyCommandsOpts{Scope: gotgbot.BotCommandScopeAllChatAdministrators{}})
	Bot.DeleteMyCommands(&gotgbot.DeleteMyCommandsOpts{Scope: gotgbot.BotCommandScopeDefault{}})

	commandArray, privateCommands, adminCommands := commandMenus(commandList)

	_, err = Bot.SetMyCommands(commandArray, &gotgbot.SetMyCommandsOpts{Scope: gotgbot.BotCommandScopeAllGroupChats{}})
	menusReady := err == nil
	if err != nil {
		slog.Error(err.Error())
	}
	if _, err = Bot.SetMyCommands(privateCommands, &gotgbot.SetMyCommandsOpts{Scope: gotgbot.BotCommandScopeAllPrivateChats{}}); err != nil {
		menusReady = false
		slog.Error(err.Error())
	}

	if _, err = Bot.SetMyCommands(adminCommands, &gotgbot.SetMyCommandsOpts{Scope: gotgbot.BotCommandScopeChatAdministrators{ChatId: Config.Chat}}); err != nil {
		menusReady = false
		slog.Error(err.Error())
	}
	if menusReady {
		if err := markDeployedChatChannelsReady(seedPath); err != nil {
			slog.Error("chat channels deployment confirmation", "error", err)
		}
	}

	// Keeps retrying on its own, and logs every failure: MTProto needs a
	// direct connection to the Telegram datacenters, so it stays down when
	// they are unreachable while the Bot API works through a tunnel.
	go gotdClientInit()
	ctx, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignals()

	var reminders sync.WaitGroup
	reminders.Go(func() { runPredictions(ctx, Bot, &DB) })
	reminders.Go(func() { runPersonalReminders(ctx, Bot, &DB) })
	reminders.Go(func() { runBetReminders(ctx, Bot, &DB, Config.Chat) })
	reminders.Go(func() { runBirthdayReminders(ctx, Bot, &DB, Config.Chat) })

	<-ctx.Done()
	stopSignals()
	slog.Info("shutdown: stopping updates and waiting for running handlers", "timeout", botShutdownTimeout)
	waitReminders := func() error {
		reminders.Wait()
		return nil
	}
	if err := stopWithin(botShutdownTimeout, BotUpdater.Stop, waitReminders); err != nil {
		slog.Error("shutdown incomplete", "error", err)
		return
	}
	slog.Info("shutdown: done")
}

func GifID(bot *gotgbot.Bot, ctx *ext.Context) error {
	msg := ctx.EffectiveMessage
	if msg == nil || msg.Chat.Type != "private" {
		return nil
	}

	text := "Перешли мне GIF и ответь на неё командой /gifid."
	if reply := msg.ReplyToMessage; reply != nil && reply.Animation != nil && reply.Animation.FileId != "" {
		text = "<code>" + html.EscapeString(reply.Animation.FileId) + "</code>"
	}
	_, err := msg.Reply(bot, text, &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeHTML})
	return err
}
