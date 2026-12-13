package main

import (
	"bytes"
	"context"
	"fmt"
	"reflect"
	"strings"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/gotd/td/fileid"
	"github.com/gotd/td/telegram/downloader"
	"github.com/gotd/td/tg"
)

var memeChannel = &protoMediaChannelCache{}

// Reply with meme from thedankestmemes
// The parameter is named ctx (not context) so the MTProto helpers below can
// use the context package.
func Meme(bot *gotgbot.Bot, ctx *ext.Context) error {
	api, protoCtx, ready := mtprotoAPI()
	if !ready {
		return Reply("MTProto-клиент ещё не подключился, попробуй чуть позже.", *ctx)
	}

	return memeWithAPI(bot, ctx, api, protoCtx)
}

func memeWithAPI(bot *gotgbot.Bot, ctx *ext.Context, api *tg.Client, protoCtx context.Context) error {
	channel, err := resolveMediaChannel(api, protoCtx, "thedankestmemes", memeChannel)
	if err != nil {
		return err
	}
	//prepare message query
	messagesQuery := []tg.InputMessageClass{}
	firstMessageId := RandInt(3, 62363)
	for message_id := firstMessageId; message_id < firstMessageId+10; message_id++ {
		messageObject := tg.Message{ID: message_id}
		messagesQuery = append(messagesQuery, messageObject.AsInputMessageID())
	}
	//query messages
	var messagesResult tg.MessagesMessagesClass
	err = protoRetry(protoCtx, 2, func(callCtx context.Context) error {
		var err error
		messagesResult, err = api.ChannelsGetMessages(callCtx, &tg.ChannelsGetMessagesRequest{
			Channel: channel.AsInput(),
			ID:      messagesQuery,
		})
		return err
	})
	if err != nil {
		return err
	}
	channelMessages, ok := messagesResult.(*tg.MessagesChannelMessages)
	if !ok {
		return fmt.Errorf("get messages from @thedankestmemes: unexpected answer")
	}
	//search and download meme
	for _, mc := range channelMessages.Messages {
		if reflect.TypeOf(mc) != reflect.TypeFor[*tg.Message]() {
			continue
		}
		messageMediaClass, check := mc.(*tg.Message).GetMedia()
		if !check {
			continue
		}
		if reflect.TypeOf(messageMediaClass) == reflect.TypeFor[*tg.MessageMediaDocument]() {
			document, check := messageMediaClass.(*tg.MessageMediaDocument).GetDocument()
			if !check {
				continue
			}
			docFile, check := document.AsNotEmpty()
			if !check {
				continue
			}
			filename := protoDocumentFilename(docFile)
			if docFile.MimeType == "video/quicktime" || !protoDocumentSendable(docFile) {
				continue
			}
			buf := bytes.Buffer{}
			if err := protoDownload(protoCtx, func(callCtx context.Context) error {
				_, err := downloader.NewDownloader().Download(api, docFile.AsInputDocumentFileLocation("")).Stream(callCtx, &buf)
				return err
			}); err != nil {
				return err
			}
			if strings.Contains(docFile.MimeType, "video") {
				if docFile.MimeType == "video/quicktime" {
					_, err = bot.SendAnimation(ctx.Message.Chat.Id, gotgbot.InputFileByReader(filename, &buf), &gotgbot.SendAnimationOpts{ParseMode: gotgbot.ParseModeHTML, ReplyParameters: &gotgbot.ReplyParameters{MessageId: ctx.Message.MessageId}})
				} else {
					_, err = bot.SendVideo(ctx.Message.Chat.Id, gotgbot.InputFileByReader(filename, &buf), &gotgbot.SendVideoOpts{ParseMode: gotgbot.ParseModeHTML, SupportsStreaming: true, ReplyParameters: &gotgbot.ReplyParameters{MessageId: ctx.Message.MessageId}})
				}
			}
			if strings.Contains(docFile.MimeType, "image") {
				_, err = bot.SendPhoto(ctx.Message.Chat.Id, gotgbot.InputFileByReader(filename, &buf), &gotgbot.SendPhotoOpts{ParseMode: gotgbot.ParseModeHTML, ReplyParameters: &gotgbot.ReplyParameters{MessageId: ctx.Message.MessageId}})
			}
			return err
		} else if reflect.TypeOf(messageMediaClass) == reflect.TypeFor[*tg.MessageMediaPhoto]() {
			photo, check := messageMediaClass.(*tg.MessageMediaPhoto).GetPhoto()
			if !check {
				continue
			}
			photoFile, check := photo.AsNotEmpty()
			if !check {
				continue
			}
			if len(photoFile.Sizes) == 0 || len([]rune(photoFile.Sizes[len(photoFile.Sizes)-1].GetType())) == 0 {
				continue
			}
			fileid := fileid.FromPhoto(photoFile, []rune(photoFile.Sizes[len(photoFile.Sizes)-1].GetType())[0])
			inputfile, check := fileid.AsInputFileLocation()
			if !check {
				continue
			}
			buf := bytes.Buffer{}
			if err := protoDownload(protoCtx, func(callCtx context.Context) error {
				_, err := downloader.NewDownloader().Download(api, inputfile).Stream(callCtx, &buf)
				return err
			}); err != nil {
				return err
			}
			_, err = bot.SendPhoto(ctx.Message.Chat.Id, gotgbot.InputFileByReader(messageMediaClass.String(), &buf), &gotgbot.SendPhotoOpts{ParseMode: gotgbot.ParseModeHTML, ReplyParameters: &gotgbot.ReplyParameters{MessageId: ctx.Message.MessageId}})
			return err
		} else {
			continue
		}
	}

	return nil
}
