package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"sort"
	"strings"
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

	bot, err := telego.NewBot(token)
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	go func() {
		mux := http.NewServeMux()
		mux.Handle("/", http.FileServer(http.FS(subFS)))
		mux.HandleFunc("/submit", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			var body struct {
				InitData string `json:"initData"`
				Data     string `json:"data"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			userID, err := verifyInitData(body.InitData, token)
			if err != nil {
				log.Printf("verify initData: %v", err)
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if _, err := bot.SendMessage(r.Context(), tu.Message(tu.ID(userID),
				fmt.Sprintf("📋 QR-код:\n\n%s", body.Data),
			)); err != nil {
				log.Printf("send message: %v", err)
				http.Error(w, "send failed", http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
		log.Printf("mini app listening on :%s", port)
		if err := http.ListenAndServe(":"+port, mux); err != nil {
			log.Fatal(err)
		}
	}()

	if err := bot.SetChatMenuButton(ctx, &telego.SetChatMenuButtonParams{
		MenuButton: &telego.MenuButtonWebApp{
			Type:   "web_app",
			Text:   "QR",
			WebApp: telego.WebAppInfo{URL: webAppURL},
		},
	}); err != nil {
		log.Fatalf("set menu button: %v", err)
	}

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

	log.Println("bot started")
	if err := bh.Start(); err != nil {
		log.Fatal(err)
	}
}

func verifyInitData(initData, token string) (int64, error) {
	parsed, err := url.ParseQuery(initData)
	if err != nil {
		return 0, fmt.Errorf("parse initData: %w", err)
	}
	receivedHash := parsed.Get("hash")
	if receivedHash == "" {
		return 0, fmt.Errorf("hash missing")
	}
	parsed.Del("hash")

	keys := make([]string, 0, len(parsed))
	for k := range parsed {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var sb strings.Builder
	for i, k := range keys {
		if i > 0 {
			sb.WriteByte('\n')
		}
		sb.WriteString(k)
		sb.WriteByte('=')
		sb.WriteString(parsed.Get(k))
	}

	secretMac := hmac.New(sha256.New, []byte("WebAppData"))
	secretMac.Write([]byte(token))
	secretKey := secretMac.Sum(nil)

	checkMac := hmac.New(sha256.New, secretKey)
	checkMac.Write([]byte(sb.String()))
	expected := hex.EncodeToString(checkMac.Sum(nil))

	if !hmac.Equal([]byte(expected), []byte(receivedHash)) {
		return 0, fmt.Errorf("invalid hash")
	}

	var user struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(parsed.Get("user")), &user); err != nil {
		return 0, fmt.Errorf("parse user: %w", err)
	}
	if user.ID == 0 {
		return 0, fmt.Errorf("user id missing")
	}
	return user.ID, nil
}
