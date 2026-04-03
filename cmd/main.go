package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	keyboard "fataliti/config"
	str "fataliti/struct"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/joho/godotenv"
)

// Функция для отправки запроса к YandexGPT с улучшенной отладкой
func askYandexGPT(userMessage string, folderID string, apiKey string) (string, error) {
	log.Printf(" Отправка запроса в YandexGPT. Сообщение: %s", userMessage)
	log.Printf(" Используется Folder ID: %s", folderID)
	log.Printf(" API Key (первые 10 символов): %s...", apiKey[:10])

	// Формируем запрос
	requestBody := str.YandexGPTRequest{
		ModelURI: "gpt://" + folderID + "/yandexgpt-lite",
		CompletionOptions: str.CompletionOptions{
			Stream:      false,
			Temperature: 0.6,
			MaxTokens:   "2000",
		},
		Messages: []str.Message{
			{
				Role: "user",
				Text: userMessage,
			},
		},
	}

	jsonData, err := json.Marshal(requestBody)
	if err != nil {
		return "", fmt.Errorf("ошибка маршалинга JSON: %v", err)
	}

	log.Printf(" Отправляемый JSON: %s", string(jsonData))

	// Создаем HTTP запрос
	req, err := http.NewRequest("POST", "https://llm.api.cloud.yandex.net/foundationModels/v1/completion", bytes.NewBuffer(jsonData))
	if err != nil {
		return "", fmt.Errorf("ошибка создания запроса: %v", err)
	}

	// Устанавливаем заголовки
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Api-Key "+apiKey)
	req.Header.Set("x-folder-id", folderID)

	// Отправляем запрос с таймаутом
	client := &http.Client{
		Timeout: 30 * time.Second,
	}

	log.Println(" Отправка HTTP запроса...")
	resp, err := client.Do(req)
	if err != nil {
		log.Printf(" Ошибка HTTP запроса: %v", err)
		return "", fmt.Errorf("ошибка отправки запроса: %v", err)
	}
	defer resp.Body.Close()

	log.Printf(" Получен ответ. HTTP статус: %d %s", resp.StatusCode, resp.Status)

	// Читаем тело ответа
	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("ошибка чтения тела ответа: %v", err)
	}

	bodyString := string(bodyBytes)
	log.Printf(" Тело ответа: %s", bodyString)

	// Проверяем статус ответа
	if resp.StatusCode != http.StatusOK {
		// Пытаемся распарсить ошибку от Yandex
		var apiError str.YandexAPIError
		if err := json.Unmarshal(bodyBytes, &apiError); err == nil && apiError.Error.Message != "" {
			log.Printf(" API ошибка Yandex: %s", apiError.Error.Message)
			return "", fmt.Errorf("API ошибка: %s (код %d)", apiError.Error.Message, apiError.Error.HTTPCode)
		}
		return "", fmt.Errorf("HTTP ошибка %d: %s", resp.StatusCode, bodyString)
	}

	// Парсим ответ
	var yandexResp str.YandexGPTResponse
	if err := json.Unmarshal(bodyBytes, &yandexResp); err != nil {
		log.Printf(" Ошибка парсинга JSON: %v", err)
		return "", fmt.Errorf("ошибка парсинга JSON: %v, тело: %s", err, bodyString)
	}

	// Проверяем наличие альтернатив
	if len(yandexResp.Result.Alternatives) == 0 {
		log.Printf(" Ответ не содержит альтернатив")
		return "", fmt.Errorf("ответ не содержит альтернатив")
	}

	// Логируем статус альтернативы
	if yandexResp.Result.Alternatives[0].Status != "" {
		log.Printf(" Статус альтернативы: %s", yandexResp.Result.Alternatives[0].Status)
	}

	text := yandexResp.Result.Alternatives[0].Message.Text
	if text == "" {
		log.Printf(" Текст ответа пуст")
		return "", fmt.Errorf("текст ответа пуст")
	}

	log.Printf(" Получен ответ от YandexGPT: %s", text)
	return text, nil
}

func main() {
	// Загружаем .env файл
	err := godotenv.Load()
	if err != nil {
		log.Println(" Предупреждение: .env файл не найден, используем переменные окружения")
	}

	// Получаем токен Telegram
	telegramToken := os.Getenv("TELEGRAM_TOKEN")
	if telegramToken == "" {
		log.Fatal(" TELEGRAM_TOKEN не найден в .env")
	}

	// Получаем API ключ Yandex
	yandexAPIKey := os.Getenv("TOKEN_YANDEX")
	if yandexAPIKey == "" {
		log.Fatal(" TOKEN_YANDEX не найден в .env")
	}

	// Получаем Folder ID Yandex Cloud
	folderID := os.Getenv("YANDEX_FOLDER_ID")
	if folderID == "" {
		log.Fatal(" YANDEX_FOLDER_ID не найден в .env")
	}

	log.Println(" Все переменные окружения загружены")

	// Создаем бота
	bot, err := tgbotapi.NewBotAPI(telegramToken)
	if err != nil {
		log.Panic("Ошибка создания бота: ", err)
	}
	bot.Debug = false // Отключаем Debug, чтобы не засорять логи
	log.Printf(" Бот авторизован как: %s", bot.Self.UserName)

	// Настройка обновлений
	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60
	updates := bot.GetUpdatesChan(u)

	// Канал для остановки
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	// Обработчик сообщений
	go func() {
		for update := range updates {
			if update.Message == nil {
				continue
			}

			log.Printf(" Получено сообщение от [%s]: %s", update.Message.From.UserName, update.Message.Text)

			msg := tgbotapi.NewMessage(update.Message.Chat.ID, "")

			// Обрабатываем команды
			switch update.Message.Text {
			case "/start":
				msg.Text = " Привет! Я бот с искусственным интеллектом YandexGPT.\n\nЗадай мне любой вопрос, и я постараюсь на него ответить!"
				msg.ReplyMarkup = keyboard.MainMenu()

			default:
				// Отправляем статус "печатает"
				chatID := update.Message.Chat.ID
				typing := tgbotapi.NewChatAction(chatID, tgbotapi.ChatTyping)
				if _, err := bot.Send(typing); err != nil {
					log.Printf(" Ошибка отправки статуса печати: %v", err)
				}

				// Отправляем запрос к YandexGPT
				answer, err := askYandexGPT(update.Message.Text, folderID, yandexAPIKey)
				if err != nil {
					log.Printf(" Ошибка при запросе к YandexGPT: %v", err)
					msg.Text = fmt.Sprintf(" Извините, произошла ошибка при обращении к ИИ.\n\nТехническая информация: %v", err)
				} else {
					msg.Text = answer
				}
			}

			if _, err := bot.Send(msg); err != nil {
				log.Printf(" Ошибка отправки сообщения: %v", err)
			}
		}
	}()

	log.Println(" Бот запущен. Нажмите Ctrl+C для остановки")
	<-stop
	log.Println(" Бот остановлен")
}
