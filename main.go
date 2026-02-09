package main

import (
	"crypto/tls"
	"fmt"
	"io"
	"jad/providers"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/joho/godotenv/autoload"
	tele "gopkg.in/telebot.v4"
)

type ProvidersList struct {
	Ytdlp     providers.Ytdlp
	GalleryDl providers.GalleryDl
}

type BotContext struct {
	Client    *tele.Bot
	Proxies   []string
	Providers ProvidersList
}

type ProgressReader struct {
	Client       *tele.Bot
	Message      *tele.Message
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
		_, _ = wc.Client.Edit(wc.Message, text)

		wc.LastUpdate = time.Now()
		wc.SpaceCounter += 1

		if wc.SpaceCounter >= 10 {
			wc.SpaceCounter = 0
		}
	}

	return n, nil
}

func createMedia(reader *ProgressReader, caption string, path string) tele.Media {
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

	if strings.HasPrefix(contentType, "image") {
		media = &tele.Photo{
			File:    tele.FromReader(reader),
			Caption: caption,
		}
	} else if strings.HasPrefix(contentType, "video") {
		media = &tele.Video{
			FileName: filename,
			File:     tele.FromReader(reader),
			Caption:  caption,
		}
	} else {
		media = &tele.Document{
			FileName: filename,
			File:     tele.FromReader(reader),
			Caption:  caption,
		}
	}

	return media
}

func processMessage(bot BotContext, requestedUrl *url.URL, c tele.Context, provider providers.Provider, proxy int, tries int) error {
	requestedUrlStr := requestedUrl.String()

	message, err := bot.Client.Send(c.Sender(), "ˁ(⦿ᴥ⦿)ˀ")
	if err != nil {
		return err
	}

	msgLastUpdate := time.Now()
	spaceCounter := 0

	result, err := provider.Process(requestedUrlStr, bot.Proxies[proxy], func() {
		if time.Since(msgLastUpdate) > 2*time.Second {
			bot.Client.Edit(message, fmt.Sprintf("%s><((('>", strings.Repeat("=", int(spaceCounter))))

			msgLastUpdate = time.Now()
			spaceCounter += 1

			if spaceCounter >= 10 {
				spaceCounter = 0
			}
		}
	})
	defer os.Remove(result.TempPath)

	if err != nil {
		tries += 1

		if tries <= 1 {
			return processMessage(bot, requestedUrl, c, &bot.Providers.GalleryDl, 0, tries)
		}

		return err
	}

	file, _ := os.Open(result.TempPath)

	reader := &ProgressReader{
		Client:     bot.Client,
		Message:    message,
		Reader:     file,
		LastUpdate: time.Now(),
	}
	media := createMedia(reader, requestedUrlStr, result.TempPath)

	_, err = bot.Client.Edit(message, media)

	if err != nil {
		return err
	}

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

func main() {
	teleClient := createHttpClient()

	pref := tele.Settings{
		Token:  os.Getenv("TOKEN"),
		Poller: &tele.LongPoller{Timeout: 10 * time.Second},
		Client: &teleClient,
	}

	b, err := tele.NewBot(pref)
	if err != nil {
		log.Fatal(err)
		return
	}

	botContext := BotContext{
		Client:  b,
		Proxies: []string{os.Getenv("PROXY_URL")},
		Providers: ProvidersList{
			Ytdlp:     providers.NewYtdlpProvider(os.Getenv("YTDLP_PATH")),
			GalleryDl: providers.NewGalleryDlProvider(os.Getenv("GALLERYDL_PATH")),
		},
	}

	b.Handle(tele.OnText, func(ctx tele.Context) error {
		var (
			text = ctx.Text()
		)

		url, err := url.ParseRequestURI(text)

		if err != nil {
			return err
		}

		err = processMessage(botContext, url, ctx, &botContext.Providers.Ytdlp, 0, 0)
		if err != nil {
			log.Println(err)
			ctx.Send("¯\\_(ツ)_/¯ ")
		}

		return nil
	})

	b.Handle(tele.OnQuery, func(ctx tele.Context) error {
		rawURL := ctx.Query().Text
		if rawURL == "" {
			return nil
		}

		article := &tele.ArticleResult{
			ResultBase: tele.ResultBase{
				ID: "1",
			},
			Title:       "Process URL",
			Description: rawURL,
			Text:        rawURL,
		}

		results := tele.Results{article}

		return ctx.Answer(&tele.QueryResponse{
			Results:   results,
			CacheTime: 5,
		})
	})

	log.Println("Beep boop")
	b.Start()
}
