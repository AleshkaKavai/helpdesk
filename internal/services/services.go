package services

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/alexeidkl/helpdesk/internal/db"
)

// OrderService управляет заказами
type OrderService struct {
	db db.Repository
}

// NewOrderService создаёт новый сервис заказов
func NewOrderService(repository db.Repository) *OrderService {
	return &OrderService{
		db: repository,
	}
}

// GetPendingOrders получает все неотправленные заказы
func (s *OrderService) GetPendingOrders(ctx context.Context) ([]*db.Order, error) {
	orders, err := s.db.GetPendingOrders(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get pending orders: %w", err)
	}
	return orders, nil
}

// GetOrdersForInitiator получает заказы конкретного инициатора
func (s *OrderService) GetOrdersForInitiator(ctx context.Context, initiatorID int64) ([]*db.Order, error) {
	filters := db.OrderFilters{
		InitiatorID: &initiatorID,
		Limit:       100,
		Offset:      0,
	}
	orders, err := s.db.GetOrders(ctx, filters)
	if err != nil {
		return nil, fmt.Errorf("failed to get orders for initiator: %w", err)
	}
	return orders, nil
}

// MarkOrderAsSent отмечает заказ как отправленный
func (s *OrderService) MarkOrderAsSent(ctx context.Context, orderID int64) error {
	err := s.db.MarkOrderAsSent(ctx, orderID)
	if err != nil {
		return fmt.Errorf("failed to mark order as sent: %w", err)
	}
	return nil
}

// CreateOrder создаёт новый заказ
func (s *OrderService) CreateOrder(ctx context.Context, order *db.Order) (*db.Order, error) {
	if order.InitiatorID == 0 {
		return nil, fmt.Errorf("initiator ID is required")
	}

	if strings.TrimSpace(order.Subject) == "" {
		return nil, fmt.Errorf("subject is required")
	}

	result, err := s.db.CreateOrder(ctx, order)
	if err != nil {
		return nil, fmt.Errorf("failed to create order: %w", err)
	}

	return result, nil
}

// MailService управляет письмами
type MailService struct {
	db db.Repository
}

// NewMailService создаёт новый сервис писем
func NewMailService(repository db.Repository) *MailService {
	return &MailService{
		db: repository,
	}
}

// GetUnprocessedMails получает необработанные письма
func (s *MailService) GetUnprocessedMails(ctx context.Context) ([]*db.Mail, error) {
	processed := 0
	filters := db.MailFilters{
		Processed: &processed,
		Limit:     100,
		Offset:    0,
	}

	mails, err := s.db.GetMails(ctx, filters)
	if err != nil {
		return nil, fmt.Errorf("failed to get unprocessed mails: %w", err)
	}

	return mails, nil
}

// GetMailsForInitiator получает письма конкретного инициатора
func (s *MailService) GetMailsForInitiator(ctx context.Context, initiatorID int64) ([]*db.Mail, error) {
	filters := db.MailFilters{
		InitiatorID: &initiatorID,
		Limit:       100,
		Offset:      0,
	}

	mails, err := s.db.GetMails(ctx, filters)
	if err != nil {
		return nil, fmt.Errorf("failed to get mails for initiator: %w", err)
	}

	return mails, nil
}

// CreateMailFromGmail создаёт письмо из Gmail
func (s *MailService) CreateMailFromGmail(ctx context.Context, initiatorEmail, fullname, messageID, subject, body, htmlBody string) (*db.Mail, error) {
	// Получаем или создаём инициатора
	initiator, err := s.db.GetInitiator(ctx, fullname, initiatorEmail)
	if err != nil {
		return nil, fmt.Errorf("failed to get/create initiator: %w", err)
	}

	// Создаём письмо
	mail := &db.Mail{
		MessageID:   messageID,
		InitiatorID: initiator.ID,
		Subject:     subject,
		Body:        body,
		HTMLBody:    htmlBody,
		Processed:   0,
	}

	result, err := s.db.CreateMail(ctx, mail)
	if err != nil {
		return nil, fmt.Errorf("failed to create mail: %w", err)
	}

	return result, nil
}

// MarkMailAsProcessed отмечает письмо как обработанное
func (s *MailService) MarkMailAsProcessed(ctx context.Context, mailID int64) error {
	err := s.db.MarkMailAsProcessed(ctx, mailID)
	if err != nil {
		return fmt.Errorf("failed to mark mail as processed: %w", err)
	}
	return nil
}

// InitiatorService управляет инициаторами
type InitiatorService struct {
	db db.Repository
}

// NewInitiatorService создаёт новый сервис инициаторов
func NewInitiatorService(repository db.Repository) *InitiatorService {
	return &InitiatorService{
		db: repository,
	}
}

// GetOrCreateInitiator получает инициатора или создаёт нового
func (s *InitiatorService) GetOrCreateInitiator(ctx context.Context, fullname, email string) (*db.Initiator, error) {
	initiator, err := s.db.GetInitiator(ctx, fullname, email)
	if err != nil {
		return nil, fmt.Errorf("failed to get/create initiator: %w", err)
	}
	return initiator, nil
}

// GetInitiatorByEmail получает инициатора по email
func (s *InitiatorService) GetInitiatorByEmail(ctx context.Context, email string) (*db.Initiator, error) {
	initiator, err := s.db.GetInitiatorByEmail(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("failed to get initiator: %w", err)
	}
	return initiator, nil
}

// GetInitiatorByID получает инициатора по ID
func (s *InitiatorService) GetInitiatorByID(ctx context.Context, id int64) (*db.Initiator, error) {
	initiator, err := s.db.GetInitiatorByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get initiator: %w", err)
	}
	return initiator, nil
}

// ProcessMailService - комплексный сервис для обработки писем
type ProcessMailService struct {
	mailService      *MailService
	orderService     *OrderService
	initiatorService *InitiatorService
	db               db.Repository
}

// NewProcessMailService создаёт сервис обработки писем
func NewProcessMailService(db db.Repository) *ProcessMailService {
	return &ProcessMailService{
		mailService:      NewMailService(db),
		orderService:     NewOrderService(db),
		initiatorService: NewInitiatorService(db),
		db:               db,
	}
}

// ProcessMail обрабатывает письмо и создаёт заказ
func (s *ProcessMailService) ProcessMail(ctx context.Context, mail *db.Mail) (*db.Order, error) {
	// Начинаем транзакцию
	tx, err := s.db.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}

	// Получаем инициатора
	initiator, err := tx.GetInitiatorByEmail(ctx, mail.MessageID)
	if err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("failed to get initiator: %w", err)
	}

	// Создаём заказ
	order := &db.Order{
		InitiatorID: initiator.ID,
		Subject:     mail.Subject,
		Comment:     mail.Body,
		Send:        0,
		Created:     time.Now(),
		Updated:     time.Now(),
	}

	result, err := tx.CreateOrder(ctx, order)
	if err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("failed to create order: %w", err)
	}

	// Отмечаем письмо как обработанное
	mail.Processed = 1
	mail.Updated = time.Now()
	_, err = tx.ExecuteQuery(ctx, "UPDATE mail SET processed = 1 WHERE id = ?", mail.ID)
	if err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("failed to mark mail as processed: %w", err)
	}

	// Коммитим
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return result, nil
}

// NotificationService - сервис отправки уведомлений
type NotificationService struct {
	db db.Repository
}

// NewNotificationService создаёт сервис уведомлений
func NewNotificationService(db db.Repository) *NotificationService {
	return &NotificationService{
		db: db,
	}
}

// SendPendingOrderNotifications отправляет уведомления о ожидающих заказах
func (s *NotificationService) SendPendingOrderNotifications(ctx context.Context) error {
	// Получаем все неотправленные заказы
	status := 0
	filters := db.OrderFilters{
		Status: &status,
		Limit:  1000,
	}

	orders, err := s.db.GetOrders(ctx, filters)
	if err != nil {
		return fmt.Errorf("failed to get pending orders: %w", err)
	}

	// Отправляем каждый заказ (в реальном коде здесь SMTP логика)
	for _, order := range orders {
		// TODO: Отправить email по order.UserMail и order.ExecMail

		// Отмечаем как отправленный
		if err := s.db.MarkOrderAsSent(ctx, order.ID); err != nil {
			// Логируем ошибку, но продолжаем
			fmt.Printf("Failed to mark order %d as sent: %v\n", order.ID, err)
		}
	}

	return nil
}
