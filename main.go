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
	Cobalt providers.Cobalt
	Ytdlp  providers.Ytdlp
}

type BotContext struct {
	Client    *tele.Bot
	Proxies   []string
	Providers ProvidersList
}

type WriteCounter struct {
	Client       *tele.Bot
	Message      *tele.Message
	SpaceCounter int
	LastUpdate   time.Time
}

func (wc *WriteCounter) Write(p []byte) (n int, err error) {
	n = len(p)

	if time.Since(wc.LastUpdate) > 550*time.Millisecond {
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

func createMedia(contentType string, caption string, path string, customfilename *string) tele.Media {
	var media tele.Media
	var filename string
	if customfilename != nil {
		filename = *customfilename
	} else {
		filename = filepath.Base(path)
	}

	if contentType == "" {
		ext := strings.ToLower(filepath.Ext(filename))

		switch ext {
		case ".mp4", ".webm":
			contentType = "video"
		case ".jpg", ".jpeg", ".webp":
			contentType = "image"
		}
	}

	if strings.HasPrefix(contentType, "image") {
		media = &tele.Photo{
			File:    tele.FromDisk(path),
			Caption: caption,
		}
	} else if strings.HasPrefix(contentType, "video") {
		media = &tele.Video{
			FileName: filename,
			File:     tele.FromDisk(path),
			Caption:  caption,
		}
	} else {
		media = &tele.Document{
			FileName: filename,
			File:     tele.FromDisk(path),
			Caption:  caption,
		}
	}

	return media
}

func processMessage(bot BotContext, requestedUrl *url.URL, c tele.Context, proxy int) error {
	var provider providers.Provider

	hostname := requestedUrl.Hostname()

	switch hostname {
	case "www.youtube.com", "youtube.com", "youtu.be":
		provider = &bot.Providers.Ytdlp
	default:
		provider = &bot.Providers.Cobalt
	}

	requestedUrlStr := requestedUrl.String()

	message, err := bot.Client.Send(c.Sender(), "ˁ(⦿ᴥ⦿)ˀ")
	if err != nil {
		return err
	}

	result, cancel, err := provider.Process(requestedUrlStr, bot.Proxies[proxy])
	defer cancel()

	if err != nil {
		if len(result.TempPath) > 0 {
			os.Remove(result.TempPath)
		}

		return err
	}

	var media tele.Media
	if len(result.TempPath) > 0 {
		media = createMedia(result.ContentType, requestedUrlStr, result.TempPath, nil)
		defer os.Remove(result.TempPath)
	} else {
		counter := &WriteCounter{
			Client:       bot.Client,
			Message:      message,
			SpaceCounter: 0,
		}
		tee := io.TeeReader(result.Reader, counter)
		tmp, err := os.CreateTemp("", fmt.Sprintf("%d-*", c.Sender().ID))

		_, err = io.Copy(tmp, tee)

		if err != nil {
			return err
		}

		defer os.Remove(tmp.Name())
		result.Reader.Close()

		media = createMedia(result.ContentType, requestedUrlStr, tmp.Name(), &result.Filename)
	}
	bot.Client.Edit(message, "^⨀ᴥ⨀^")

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

	cobaltClient := createHttpClient()

	botContext := BotContext{
		Client:  b,
		Proxies: []string{os.Getenv("PROXY_URL")},
		Providers: ProvidersList{
			Cobalt: providers.NewCobaltProvider(os.Getenv("COBALT_API"), &cobaltClient),
			Ytdlp:  providers.NewYtdlpProvider(os.Getenv("YTDLP_PATH")),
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

		err = processMessage(botContext, url, ctx, 0)
		if err != nil {
			log.Println(err)
			ctx.Send("¯\\_(ツ)_/¯ ")
		}

		return nil
	})

	log.Println("Beep boop")
	b.Start()
}
