package main

import (
	"context"
	"fmt"
	"log"
	"net/http"

	"github.com/alexeidkl/helpdesk/internal/auth"
	"github.com/alexeidkl/helpdesk/internal/mail"
)

// Example1_BasicAuthFlow демонстрирует получение OAuth2 токена
func Example1_BasicAuthFlow() {
	ctx := context.Background()

	// 1. Загружаем OAuth2 конфиг из файла credentials.json
	config, err := auth.LoadConfigFromFile(ctx, "credentials.json",
		"https://www.googleapis.com/auth/gmail.readonly")
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// 2. Получаем HTTP клиент (с токеном из файла или через web flow)
	client, err := auth.GetClient(ctx, nil, config, "~/.helpdesk/token.json", nil)
	if err != nil {
		log.Fatalf("Failed to get client: %v", err)
	}

	fmt.Println("✓ OAuth2 client ready")
	_ = client // используется ниже
}

// Example2_FetchAndParseMessages показывает как получить письма из Gmail
func Example2_FetchAndParseMessages(httpClient *http.Client) {
	ctx := context.Background()

	// 1. Инициализируем Gmail клиент
	gmailClient, err := mail.NewGmailClient(httpClient)
	if err != nil {
		log.Fatalf("Failed to create Gmail client: %v", err)
	}

	// 2. Получаем недавние письма (за последний час, максимум 5)
	messages, err := gmailClient.FetchRecentMessages(ctx, 1, 5)
	if err != nil {
		log.Fatalf("Failed to fetch messages: %v", err)
	}

	// 3. Обрабатываем письма
	for i, msg := range messages {
		fmt.Printf("\n=== Message %d ===\n", i+1)
		fmt.Printf("From: %s\n", msg.From)
		fmt.Printf("Subject: %s\n", msg.Subject)
		fmt.Printf("Date: %s\n", msg.Date)

		plainTextLen := len(msg.PlainText)
		if plainTextLen > 100 {
			fmt.Printf("Plain Text: %s...\n", msg.PlainText[:100])
		} else if plainTextLen > 0 {
			fmt.Printf("Plain Text: %s\n", msg.PlainText)
		}

		// Вложения
		if len(msg.Attachments) > 0 {
			fmt.Printf("Attachments:\n")
			for _, att := range msg.Attachments {
				fmt.Printf("  - %s (%s)\n", att.Filename, att.MimeType)
			}
		}

		// Встроенные изображения
		if len(msg.InlineImages) > 0 {
			fmt.Printf("Inline Images: %d\n", len(msg.InlineImages))
		}
	}
}

// Example3_BatchProcessing показывает как обработать много писем
func Example3_BatchProcessing(gmailClient *mail.GmailClient) {
	ctx := context.Background()

	// Получаем список ID писем из Gmail
	messageIDs := []string{"msg1", "msg2", "msg3", "msg4", "msg5"}

	// Получаем и парсим всё в одном вызове
	// Если ошибка для одного письма - продолжаем обработку остальных
	messages, err := gmailClient.FetchAndParseBatch(ctx, messageIDs)
	if err != nil {
		log.Printf("Some messages failed to parse: %v", err)
	}

	fmt.Printf("Successfully processed: %d messages\n", len(messages))

	// Сохраняем в БД (интеграция с internal/services)
	for _, msg := range messages {
		fmt.Printf("Processing: %s from %s\n", msg.Subject, msg.From)
		// здесь вызываем MailService.CreateMailFromGmail()
	}
}

// Example4_MessageParsing показывает прямое использование Parser
func Example4_MessageParsing() {
	// Очищаем HTML теги из текста
	htmlContent := `<html>
		<head><title>Test</title></head>
		<body>
			<p>Hello <strong>World</strong>!</p>
		</body>
	</html>`

	plainText := mail.StripHTMLTags(htmlContent)
	fmt.Printf("Plain text: %s\n", plainText)

	// Нормализуем charset
	oldCharset := "charset=windows-1251"
	newCharset := mail.NormalizeCharset(oldCharset)
	fmt.Printf("Normalized: %s\n", newCharset)
}

// Example5_HandleErrors показывает обработку ошибок
func Example5_HandleErrors() {
	// Проверяем существование файла
	_, err := auth.TokenFromFile("/nonexistent/token.json")
	if auth.IsNotExist(err) {
		fmt.Println("Token file not found - need to do OAuth2 web flow")
	} else if err != nil {
		fmt.Printf("Other error: %v\n", err)
	}

	// Чтение токена с fallback
	tokenPath := "~/.helpdesk/token.json"
	token, err := auth.TokenFromFile(tokenPath)
	if auth.IsNotExist(err) {
		// Токена нет - требуется интерактивная аутентификация
		fmt.Println("Need to authenticate via browser...")
		// GetClient сам делает этот flow
	} else if err != nil {
		log.Fatalf("Error reading token: %v", err)
	} else {
		fmt.Printf("Loaded token with expiry: %v\n", token.Expiry)
	}
}

// Example6_RealWorldIntegration показывает интеграцию с сервисом
func Example6_RealWorldIntegration() {
	// 1. Инициализируем OAuth2
	// config, _ := auth.LoadConfigFromFile(ctx, "credentials.json", scopes...)
	// httpClient, _ := auth.GetClient(ctx, config, tokenPath, nil)

	// 2. Создаём Gmail клиент
	// gmailClient, _ := mail.NewGmailClient(httpClient)

	// 3. Используем в сервисе (интеграция с internal/services)
	// mailService := services.NewMailService(db)
	//
	// messages, _ := gmailClient.FetchRecentMessages(ctx, 1, 10)
	// for _, msg := range messages {
	//     mailService.CreateMailFromGmail(ctx, msg)
	// }

	// 4. Отмечаем письма как обработанные
	// gmailClient.MarkAsRead(ctx, msg.MessageID)

	fmt.Println("Real world integration example")
}

/*
USAGE SCENARIOS:

1. OAuth2 Setup (один раз при первом запуске)
   - Запустить с credentials.json
   - Аутентификация через браузер
   - Сохранение токена в ~/.helpdesk/token.json

2. Regular Email Polling (periodic job)
   - Загрузить конфиг и токен
   - Получить недавние письма (last 5 mins)
   - Спарсить каждое письмо
   - Сохранить в БД через MailService

3. Batch Processing (manual/admin)
   - Получить список ID из памяти/очереди
   - FetchAndParseBatch для параллельной обработки
   - Обработать ошибки на письмо
   - Продолжить работу

4. Error Recovery
   - Проверить файл токена (IsNotExist)
   - При отсутствии - запустить web flow
   - Persister токен (SaveToken)
   - Повторить операцию

*/
