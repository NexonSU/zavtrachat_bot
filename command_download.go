package main

import (
	cntx "context"
	"fmt"
	"html"
	"os"
	"strings"
	"unicode/utf16"

	"github.com/NexonSU/go-ytdlp"
	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

// Convert given  file
func Download(bot *gotgbot.Bot, context *ext.Context) error {
	if context.Message.ReplyToMessage == nil && len(context.Args()) < 2 {
		return Reply("Пример использования: <code>/download {ссылка на ютуб/твиттер}</code>\nИли отправь в ответ на какое-либо сообщение с ссылкой <code>/download</code>", *context)
	}

	if strings.Contains(context.EffectiveMessage.Text, " remove") {
		context.EffectiveMessage.Delete(Bot, nil)
	} else {
		context.EffectiveMessage.SetReaction(Bot, &gotgbot.SetMessageReactionOpts{
			Reaction: []gotgbot.ReactionType{gotgbot.ReactionTypeEmoji{Emoji: "👀"}},
		})
	}

	link := ""
	message := &gotgbot.Message{}

	if context.Message.ReplyToMessage == nil {
		message = context.Message
	} else {
		message = context.Message.ReplyToMessage
	}

	stopDownloadAction := startMediaChatAction(bot, context.EffectiveChat.Id, gotgbot.ChatActionRecordVideo)
	defer stopDownloadAction()

	for _, entity := range message.Entities {
		if entity.Type == "url" || entity.Type == "text_link" {
			link = entity.Url
			if link == "" {
				link = gotgbot.ParseEntity(message.Text, entity).Text
			}
		}
	}

	if link == "" {
		return fmt.Errorf("каких-либо ссылок не найдено")
	}
	jobCtx, release, err := mediaTasks.acquire(cntx.Background())
	if err != nil {
		return err
	}
	defer release()
	workdir, err := os.MkdirTemp(os.TempDir(), "zavtra-download-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(workdir)
	filePath := workdir + "/video.mp4"

	ytdlpDownload := ytdlp.
		New().
		PrintJSON().
		NoProgress().
		NoPlaylist().
		NoOverwrites().
		Format("bv*[height<=720][ext=mp4][vcodec^=avc1]+ba").
		RecodeVideo("mp4").
		EmbedMetadata().
		NoEmbedChapters().
		Output(filePath).
		MaxFileSize("512M")

	extInfos, err := runMediaDownload(jobCtx, ytdlpDownload, link)
	if err != nil {
		return err
	}

	if len(extInfos) == 0 {
		return fmt.Errorf("невозможно извлечь информацию из yt-dlp")
	}

	extInfo := extInfos[0]

	stopDownloadAction()
	stopUploadAction := startMediaChatAction(bot, context.EffectiveChat.Id, gotgbot.ChatActionUploadVideo)
	defer stopUploadAction()
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()
	videoOpts := &gotgbot.SendVideoOpts{
		ParseMode:         gotgbot.ParseModeHTML,
		SupportsStreaming: true,
		ReplyParameters: &gotgbot.ReplyParameters{
			MessageId:                context.EffectiveMessage.MessageId,
			AllowSendingWithoutReply: true,
		}}
	if extInfo.Duration != nil {
		videoOpts.Duration = int64(*extInfo.Duration)
	}
	if extInfo.Width != nil {
		videoOpts.Width = int64(*extInfo.Width)
	}
	if extInfo.Height != nil {
		videoOpts.Height = int64(*extInfo.Height)
	}
	if extInfo.Thumbnail != nil {
		videoOpts.Cover = gotgbot.InputFileByURL(*extInfo.Thumbnail)
	}
	caption := ""
	title := ""
	if extInfo.Title != nil {
		title = html.EscapeString(*extInfo.Title)
		caption = downloadCaption(*extInfo.Title, extInfo.Description)
	}
	if title == "" {
		title = f.Name()
	}
	if strings.Contains(context.EffectiveMessage.Text, " caption") && caption != "" {
		videoOpts.Caption = caption
	}
	_, err = bot.SendVideo(context.Message.Chat.Id, gotgbot.InputFileByReader(title+".mp4", f), videoOpts)
	f.Close()
	os.Remove(filePath)
	return err
}

func downloadCaption(title string, description *string) string {
	if cut, ok := truncateUTF16(title, 1000); ok {
		title = cut + "..."
	}
	if description == nil {
		return html.EscapeString(title)
	}
	budget := max(0, 1000-betTextUnits(title)-1)
	text, suffix := *description, ""
	if cut, ok := truncateUTF16(text, budget); ok {
		text, suffix = cut, "..."
	}
	return html.EscapeString(title) + "\n<blockquote expandable>" + html.EscapeString(text) + suffix + "</blockquote>"
}

func truncateUTF16(s string, limit int) (string, bool) {
	units := 0
	for i, r := range s {
		units += utf16.RuneLen(r)
		if units > limit {
			return s[:i], true
		}
	}
	return s, false
}
