package main

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/mymmrac/telego"
	th "github.com/mymmrac/telego/telegohandler"
	tu "github.com/mymmrac/telego/telegoutil"
)

//go:embed static
var staticFiles embed.FS

func main() {
	token := os.Getenv("BOT_TOKEN")
	if token == "" {
		log.Fatal("BOT_TOKEN is required")
	}
	webAppURL := os.Getenv("WEBAPP_URL")
	if webAppURL == "" {
		log.Fatal("WEBAPP_URL is required (must be HTTPS, e.g. via ngrok)")
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	subFS, err := fs.Sub(staticFiles, "static")
	if err != nil {
		log.Fatal(err)
	}

	go func() {
		mux := http.NewServeMux()
		mux.Handle("/", http.FileServer(http.FS(subFS)))
		log.Printf("mini app listening on :%s", port)
		if err := http.ListenAndServe(":"+port, mux); err != nil {
			log.Fatal(err)
		}
	}()

	bot, err := telego.NewBot(token)
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	updates, err := bot.UpdatesViaLongPolling(ctx, nil)
	if err != nil {
		log.Fatal(err)
	}

	bh, err := th.NewBotHandler(bot, updates)
	if err != nil {
		log.Fatal(err)
	}

	bh.Handle(func(ctx *th.Context, update telego.Update) error {
		chatID := tu.ID(update.Message.Chat.ID)
		_, err := ctx.Bot().SendMessage(ctx, tu.Message(chatID,
			"Нажмите кнопку, чтобы открыть сканер QR-кодов:",
		).WithReplyMarkup(&telego.ReplyKeyboardMarkup{
			Keyboard: [][]telego.KeyboardButton{
				{{
					Text:   "📷 Сканировать QR-код",
					WebApp: &telego.WebAppInfo{URL: webAppURL},
				}},
			},
			ResizeKeyboard: true,
		}))
		return err
	}, th.CommandEqual("start"))

	bh.Handle(func(ctx *th.Context, update telego.Update) error {
		chatID := tu.ID(update.Message.Chat.ID)
		data := update.Message.WebAppData.Data
		_, err := ctx.Bot().SendMessage(ctx, tu.Message(chatID,
			fmt.Sprintf("📋 QR-код:\n\n%s", data),
		))
		return err
	}, func(_ context.Context, update telego.Update) bool {
		return update.Message != nil && update.Message.WebAppData != nil
	})

	log.Println("bot started")
	if err := bh.Start(); err != nil {
		log.Fatal(err)
	}
}
