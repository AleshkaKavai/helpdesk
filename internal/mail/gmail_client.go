package mail

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"google.golang.org/api/gmail/v1"
	"google.golang.org/api/option"
)

// GmailClient обертка над gmail.Service для удобной работы с письмами
type GmailClient struct {
	service *gmail.Service
	parser  *Parser
}

// NewGmailClient создаёт новый Gmail клиент
func NewGmailClient(client *http.Client) (*GmailClient, error) {
	service, err := gmail.NewService(context.Background(), option.WithHTTPClient(client))
	if err != nil {
		return nil, fmt.Errorf("create gmail service: %w", err)
	}
	return &GmailClient{
		service: service,
		parser:  NewParser(),
	}, nil
}

// FetchMessages получает список писем из папки (или все письма если folder пуста)
func (gc *GmailClient) FetchMessages(ctx context.Context, query string, maxResults int64) ([]*gmail.Message, error) {
	// Установим лимит в разумное значение
	if maxResults == 0 {
		maxResults = 10
	}
	if maxResults > 100 {
		maxResults = 100
	}

	call := gc.service.Users.Messages.List("me").
		Q(query).
		MaxResults(maxResults)

	result, err := call.Do()
	if err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}

	if len(result.Messages) == 0 {
		return []*gmail.Message{}, nil
	}

	return result.Messages, nil
}

// FetchMessageWithAttachments получает полное письмо с вложениями (и id вложений)
func (gc *GmailClient) FetchMessageWithAttachments(ctx context.Context, messageID string) (interface{}, error) {
	msg, err := gc.service.Users.Messages.Get("me", messageID).Format("full").Do()
	if err != nil {
		return nil, fmt.Errorf("get message %s: %w", messageID, err)
	}
	return msg, nil
}

// FetchAttachment получает содержимое вложения по его ID
func (gc *GmailClient) FetchAttachment(ctx context.Context, messageID, attachmentID string) ([]byte, error) {
	attachment, err := gc.service.Users.Messages.Attachments.Get("me", messageID, attachmentID).Do()
	if err != nil {
		return nil, fmt.Errorf("get attachment: %w", err)
	}

	// Attachment.Data содержит base64-encoded данные
	if attachment.Data == "" {
		return []byte{}, nil
	}

	return []byte(attachment.Data), nil
}

// ParseMessage парсит полученное письмо в структурированный формат
func (gc *GmailClient) ParseMessage(ctx context.Context, rawMessage interface{}) (*GmailMessage, error) {
	msg, ok := rawMessage.(*gmail.Message)
	if !ok {
		return nil, fmt.Errorf("invalid message type: %T", rawMessage)
	}
	return gc.parser.Parse(ctx, msg)
}

// FetchAndParse получает письмо и сразу же парсит его
func (gc *GmailClient) FetchAndParse(ctx context.Context, messageID string) (*GmailMessage, error) {
	msg, err := gc.FetchMessageWithAttachments(ctx, messageID)
	if err != nil {
		return nil, fmt.Errorf("fetch message: %w", err)
	}

	gmailMsg, ok := msg.(*gmail.Message)
	if !ok {
		return nil, fmt.Errorf("invalid message type: %T", msg)
	}

	parsed, err := gc.ParseMessage(ctx, gmailMsg)
	if err != nil {
		return nil, fmt.Errorf("parse message: %w", err)
	}

	return parsed, nil
}

// FetchAndParseBatch получает и парсит несколько писем
func (gc *GmailClient) FetchAndParseBatch(ctx context.Context, messageIDs []string) ([]*GmailMessage, error) {
	results := make([]*GmailMessage, 0, len(messageIDs))

	for _, msgID := range messageIDs {
		parsed, err := gc.FetchAndParse(ctx, msgID)
		if err != nil {
			// логируем ошибку но продолжаем обработку остальных
			fmt.Printf("warning: failed to fetch/parse message %s: %v\n", msgID, err)
			continue
		}
		results = append(results, parsed)
	}

	return results, nil
}

// FetchRecentMessages получает недавние письма (за последние N часов)
func (gc *GmailClient) FetchRecentMessages(ctx context.Context, hours int, maxResults int64) ([]*GmailMessage, error) {
	if hours <= 0 {
		hours = 1
	}

	// Формируем query для поиска писем за последние N часов
	since := time.Now().Add(-time.Duration(hours) * time.Hour).Format("2006/01/02")
	query := fmt.Sprintf("after:%s", since)

	messages, err := gc.FetchMessages(ctx, query, maxResults)
	if err != nil {
		return nil, fmt.Errorf("fetch recent messages: %w", err)
	}

	// Получаем полные версии писем с парсингом
	results := make([]*GmailMessage, 0, len(messages))
	for _, msg := range messages {
		parsed, err := gc.FetchAndParse(ctx, msg.Id)
		if err != nil {
			fmt.Printf("warning: failed to parse message %s: %v\n", msg.Id, err)
			continue
		}
		results = append(results, parsed)
	}

	return results, nil
}

// FetchRecentMessages получает недавние непрочитанные письма (за последние N часов)
func (gc *GmailClient) FetchRecentUnreadMessages(ctx context.Context, hours int, maxResults int64) ([]*GmailMessage, error) {
	if hours <= 0 {
		hours = 1
	}

	// Формируем query для поиска непрочитанных писем за последние N часов
	since := time.Now().Add(-time.Duration(hours) * time.Hour).Format("2006/01/02")
	query := fmt.Sprintf("after:%s is:unread", since)

	messages, err := gc.FetchMessages(ctx, query, maxResults)
	if err != nil {
		return nil, fmt.Errorf("fetch recent unread messages: %w", err)
	}

	// Получаем полные версии писем с парсингом
	results := make([]*GmailMessage, 0, len(messages))
	for _, msg := range messages {
		parsed, err := gc.FetchAndParse(ctx, msg.Id)
		if err != nil {
			fmt.Printf("warning: failed to parse message %s: %v\n", msg.Id, err)
			continue
		}
		results = append(results, parsed)
	}

	return results, nil
}

// GetLabels получает список всех меток (папок)
func (gc *GmailClient) GetLabels(ctx context.Context) ([]*gmail.Label, error) {
	result, err := gc.service.Users.Labels.List("me").Do()
	if err != nil {
		return nil, fmt.Errorf("list labels: %w", err)
	}
	return result.Labels, nil
}

// MarkAsRead отмечает письмо как прочитанное
func (gc *GmailClient) MarkAsRead(ctx context.Context, messageID string) error {
	_, err := gc.service.Users.Messages.Modify("me", messageID, &gmail.ModifyMessageRequest{
		RemoveLabelIds: []string{"UNREAD"},
	}).Do()
	if err != nil {
		return fmt.Errorf("mark as read: %w", err)
	}
	return nil
}

// MarkAsUnread отмечает письмо как непрочитанное
func (gc *GmailClient) MarkAsUnread(ctx context.Context, messageID string) error {
	_, err := gc.service.Users.Messages.Modify("me", messageID, &gmail.ModifyMessageRequest{
		AddLabelIds: []string{"UNREAD"},
	}).Do()
	if err != nil {
		return fmt.Errorf("mark as unread: %w", err)
	}
	return nil
}

// MoveToTrash перемещает письмо в корзину
func (gc *GmailClient) MoveToTrash(ctx context.Context, messageID string) error {
	_, err := gc.service.Users.Messages.Trash("me", messageID).Do()
	if err != nil {
		return fmt.Errorf("move to trash: %w", err)
	}
	return nil
}

// GetMessage получает письмо в формате text (без полного парсинга)
func (gc *GmailClient) GetMessage(ctx context.Context, messageID string) (*gmail.Message, error) {
	msg, err := gc.service.Users.Messages.Get("me", messageID).Format("minimal").Do()
	if err != nil {
		return nil, fmt.Errorf("get message: %w", err)
	}
	return msg, nil
}
