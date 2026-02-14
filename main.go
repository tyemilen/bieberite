package main

import (
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"dokinar.ik/bieberite/providers"
	_ "github.com/joho/godotenv/autoload"
	tele "gopkg.in/telebot.v4"
)

type ProvidersList struct {
	Ytdlp     providers.Ytdlp
	GalleryDl providers.GalleryDl
}

type BotContext struct {
	Client        *tele.Bot
	PrivChannelId int64
	Proxies       []string
	Providers     ProvidersList
}

type ProgressReader struct {
	EditMessage  func(content interface{})
	SpaceCounter int
	Reader       io.Reader
	LastUpdate   time.Time
}

func (wc *ProgressReader) Read(p []byte) (n int, err error) {
	n, err = wc.Reader.Read(p)

	if n == 0 && err != nil {
		return n, err
	}

	if time.Since(wc.LastUpdate) > 2*time.Second {
		text := fmt.Sprintf("%s><((('>", strings.Repeat("~", int(wc.SpaceCounter)))
		wc.EditMessage(text)

		wc.LastUpdate = time.Now()
		wc.SpaceCounter += 1

		if wc.SpaceCounter >= 10 {
			wc.SpaceCounter = 0
		}
	}

	return n, nil
}

func createMedia(bot BotContext, reader *ProgressReader, url string, path string, useCached bool) (tele.Media, error) {
	var media tele.Media

	filename := filepath.Base(path)

	var contentType string

	ext := strings.ToLower(filepath.Ext(filename))

	switch ext {
	case ".mp4", ".webm":
		contentType = "video"
	case ".jpg", ".jpeg", ".webp", ".png":
		contentType = "image"
	}

	if useCached {
		var tempMedia tele.Media
		if strings.HasPrefix(contentType, "image") {
			tempMedia = &tele.Photo{
				File: tele.FromReader(reader),
			}
			media = &tele.Photo{
				Caption: url,
			}
		} else if strings.HasPrefix(contentType, "video") {
			tempMedia = &tele.Video{
				FileName: filename,
				File:     tele.FromReader(reader),
			}
			media = &tele.Video{
				FileName: filename,
				Caption:  url,
			}
		} else {
			tempMedia = &tele.Document{
				FileName: filename,
				File:     tele.FromReader(reader),
			}
			media = &tele.Document{
				FileName: filename,
				Caption:  url,
			}
		}

		sent, err := bot.Client.Send(tele.ChatID(bot.PrivChannelId), tempMedia)

		if err != nil {
			return media, err
		}

		media.MediaFile().FileID = sent.Media().MediaFile().FileID
	} else {
		if strings.HasPrefix(contentType, "image") {
			media = &tele.Photo{
				File:    tele.FromReader(reader),
				Caption: url,
			}
		} else if strings.HasPrefix(contentType, "video") {
			media = &tele.Video{
				FileName: filename,
				File:     tele.FromReader(reader),
				Caption:  url,
			}
		} else {
			media = &tele.Document{
				FileName: filename,
				File:     tele.FromReader(reader),
				Caption:  url,
			}
		}
	}

	return media, nil
}

func createOnProgressCb(editMessage func(content interface{}), statusStr string) func() {
	lastUpdate := time.Now()
	count := 0

	return func() {
		if time.Since(lastUpdate) > 2*time.Second {
			editMessage(fmt.Sprintf("%s><((('>", strings.Repeat(statusStr, int(count))))
			lastUpdate = time.Now()
			count += 1

			if count >= 10 {
				count = 0
			}
		}
	}
}

func processMessage(editMessage func(content interface{}), bot BotContext, requestedUrl *url.URL, provider providers.Provider, fileType int, proxy int, useCached bool) error {
	requestedUrlStr := requestedUrl.String()

	result, err := provider.Process(requestedUrlStr, bot.Proxies[proxy], fileType, createOnProgressCb(editMessage, "="))
	defer os.Remove(result.TempPath)

	if err != nil {
		return err
	}

	file, err := os.Open(result.TempPath)

	if err != nil {
		return err
	}

	reader := &ProgressReader{
		EditMessage: editMessage,
		Reader:      file,
		LastUpdate:  time.Now(),
	}
	media, err := createMedia(bot, reader, requestedUrlStr, result.TempPath, useCached)

	if err != nil {
		return err
	}

	editMessage(media)

	return nil
}

func createHttpClient() http.Client {
	proxyURL, _ := url.Parse(os.Getenv("PROXY_URL"))
	tr := &http.Transport{
		Proxy: http.ProxyURL(proxyURL),
		TLSClientConfig: &tls.Config{
			MaxVersion: tls.VersionTLS12,
		},
	}
	return http.Client{Transport: tr}
}

const ERROR_MESSAGE = "¯\\_(ツ)_/¯"

func main() {
	teleClient := createHttpClient()

	pref := tele.Settings{
		Token:  os.Getenv("TOKEN"),
		Poller: &tele.LongPoller{Timeout: 10 * time.Second},
		Client: &teleClient,
	}

	bot, err := tele.NewBot(pref)
	if err != nil {
		log.Fatal(err)
		return
	}

	channelId, err := strconv.ParseInt(os.Getenv("CHANNEL_ID"), 10, 64)

	if err != nil {
		log.Fatal(err)
		return
	}

	botContext := BotContext{
		Client:        bot,
		PrivChannelId: channelId,
		Proxies:       []string{os.Getenv("PROXY_URL")},
		Providers: ProvidersList{
			Ytdlp:     providers.NewYtdlpProvider(os.Getenv("YTDLP_PATH")),
			GalleryDl: providers.NewGalleryDlProvider(os.Getenv("GALLERYDL_PATH"), os.Getenv("GALLERYDL_CONF_PATH")),
		},
	}

	bot.Handle(tele.OnText, func(ctx tele.Context) error {
		var (
			text = ctx.Text()
		)

		if !strings.HasPrefix(text, "http") || !strings.HasPrefix(text, "https") || strings.Contains(text, "playlist?list=") {
			ctx.Send(ERROR_MESSAGE)
			return nil
		}

		url, err := url.ParseRequestURI(text)

		if err != nil {
			ctx.Send(ERROR_MESSAGE)
			return err
		}

		message, err := bot.Send(ctx.Sender(), "ˁ(⦿ᴥ⦿)ˀ")
		if err != nil {
			return err
		}

		editMessage := func(content interface{}) {
			bot.Edit(message, content)
		}

		var provider providers.Provider
		format, _ := botContext.Providers.Ytdlp.GetFormatAuto(url.String(), botContext.Proxies[0], createOnProgressCb(editMessage, "?"))

		switch format {
		case providers.FILE_AUDIO, providers.FILE_VIDEO, providers.FILE_MAYBE_GIF:
			provider = &botContext.Providers.Ytdlp
		case providers.FILE_NONE:
			editMessage(ERROR_MESSAGE)
			return nil
		default:
			provider = &botContext.Providers.GalleryDl
		}

		err = processMessage(editMessage, botContext, url, provider, format, 0, false)
		if err != nil {
			log.Println(err)
			editMessage(ERROR_MESSAGE)
		}

		return err
	})

	bot.Handle(tele.OnInlineResult, func(ctx tele.Context) error {
		result := ctx.InlineResult()

		if result.MessageID == "" {
			return errors.New("how")
		}
		url, err := url.ParseRequestURI(result.Query)

		if err != nil {
			return err
		}

		editMessage := func(content interface{}) {
			bot.Edit(result, content)
		}

		var provider providers.Provider
		format, _ := botContext.Providers.Ytdlp.GetFormatAuto(url.String(), botContext.Proxies[0], createOnProgressCb(editMessage, "?"))

		switch format {
		case providers.FILE_AUDIO, providers.FILE_VIDEO, providers.FILE_MAYBE_GIF:
			provider = &botContext.Providers.Ytdlp
		case providers.FILE_NONE:
			editMessage(ERROR_MESSAGE)
			return nil
		default:
			provider = &botContext.Providers.GalleryDl
		}

		err = processMessage(editMessage, botContext, url, provider, format, 0, true)

		if err != nil {
			log.Println(err)
			editMessage(ERROR_MESSAGE)
		}
		return err
	})

	bot.Handle(tele.OnQuery, func(ctx tele.Context) error {
		rawURL := ctx.Query().Text
		if rawURL == "" {
			return nil
		}

		content := &tele.InputTextMessageContent{
			Text: rawURL,
		}

		article := &tele.ArticleResult{
			Title:       "URL",
			Description: rawURL,
			ResultBase: tele.ResultBase{
				ID: ctx.Query().ID,
				ReplyMarkup: &tele.ReplyMarkup{
					InlineKeyboard: [][]tele.InlineButton{
						{{Text: "⏳", Data: "none"}},
					},
				},
			},
		}

		article.SetContent(content)

		return ctx.Answer(&tele.QueryResponse{
			Results:   tele.Results{article},
			CacheTime: 0,
		})
	})

	log.Println("Beep boop")
	bot.Start()
}
