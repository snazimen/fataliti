package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	keyboard "fataliti/config"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/joho/godotenv"
)

func main() {
	//connect env
	err := godotenv.Load()
	if err != nil {
		log.Panic("Error loading .env")
	}
	//connect token
	token := os.Getenv("TELEGRAM_TOKEN")
	if token == "" {
		log.Fatal("Token not found")
	}
	//err token and err bot ???
	bot, err := tgbotapi.NewBotAPI(token)
	if err != nil {
		log.Panic("Error created bot", err)
	}
	bot.Debug = true
	log.Printf("bot login as :%s", bot.Self.UserName)

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60

	updates := bot.GetUpdatesChan(u)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	// func for con chat
	go func() {
		for update := range updates {
			if update.Message == nil {
				continue
			}

			log.Printf("[%s] %s", update.Message.From.UserName, update.Message.Text)

			// get message on chat
			msg := tgbotapi.NewMessage(update.Message.Chat.ID, "")

			// Обрабатываем команды
			switch update.Message.Text {
			case "/start":
				msg.Text = "Главное меню:"
				//us keyboard in fataliti/config
				msg.ReplyMarkup = keyboard.MainMenu()

			case "Кнопка 1":
				msg.Text = "Вы нажали кнопку 1"

			default:
				msg.Text = "Привет! Я получил: " + update.Message.Text
			}

			msg.ReplyToMessageID = update.Message.MessageID

			if _, err := bot.Send(msg); err != nil {
				log.Printf("err send: %v", err)
			}
		}
	}()

	//sms for stop bot
	log.Println("Бот запущен. Нажмите Ctrl+C для остановки")
	<-stop
	log.Println("Бот остановлен")
}
