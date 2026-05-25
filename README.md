# qr-tg-example

Использую https://theboroer.github.io/localtunnel-www/

### Чтобы поднять

Чтобы поднять туннель и получить домен

```
npm install -g localtunnel
lt --port 8000
```

И дальше запускаем бота

```
BOT_TOKEN=<token> WEBAPP_URL=<url> go run main.go
```
