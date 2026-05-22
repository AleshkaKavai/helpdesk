package services

import (
	"context"
	"testing"

	"github.com/alexeidkl/helpdesk/internal/db"
)

func TestOrderService_GetPendingOrders(t *testing.T) {
	ctx := context.Background()
	mock := db.NewMockConnection()

	// Создаём тестовые данные
	initiator, _ := mock.CreateInitiator(ctx, "Test User", "test@example.com")
	order1 := &db.Order{InitiatorID: initiator.ID, DisplayName: "Pending Order", Send: 0}
	order2 := &db.Order{InitiatorID: initiator.ID, DisplayName: "Sent Order", Send: 1}

	mock.CreateOrder(ctx, order1)
	mock.CreateOrder(ctx, order2)

	// Тестируем сервис
	service := NewOrderService(mock)
	pending, err := service.GetPendingOrders(ctx)

	if err != nil {
		t.Fatalf("GetPendingOrders failed: %v", err)
	}

	if len(pending) == 0 {
		t.Fatal("Expected at least one pending order")
	}

	for _, o := range pending {
		if o.Send != 0 {
			t.Fatalf("Expected send=0, got %d", o.Send)
		}
	}
}

func TestOrderService_CreateOrder(t *testing.T) {
	ctx := context.Background()
	mock := db.NewMockConnection()

	initiator, _ := mock.CreateInitiator(ctx, "Test", "test@example.com")

	service := NewOrderService(mock)
	order := &db.Order{
		InitiatorID: initiator.ID,
		Subject:     "Test Order",
		DisplayName: "Test",
	}

	result, err := service.CreateOrder(ctx, order)
	if err != nil {
		t.Fatalf("CreateOrder failed: %v", err)
	}

	if result.ID == 0 {
		t.Fatal("Order ID is 0")
	}

	if result.Subject != "Test Order" {
		t.Fatalf("Expected subject 'Test Order', got '%s'", result.Subject)
	}
}

func TestOrderService_MarkOrderAsSent(t *testing.T) {
	ctx := context.Background()
	mock := db.NewMockConnection()

	initiator, _ := mock.CreateInitiator(ctx, "Test", "test@example.com")
	order := &db.Order{InitiatorID: initiator.ID, Send: 0}
	order, _ = mock.CreateOrder(ctx, order)

	service := NewOrderService(mock)
	err := service.MarkOrderAsSent(ctx, order.ID)
	if err != nil {
		t.Fatalf("MarkOrderAsSent failed: %v", err)
	}

	updated, _ := mock.GetOrder(ctx, order.ID)
	if updated.Send != 1 {
		t.Fatalf("Expected send=1, got %d", updated.Send)
	}
}

func TestMailService_CreateMailFromGmail(t *testing.T) {
	ctx := context.Background()
	mock := db.NewMockConnection()

	service := NewMailService(mock)
	mail, err := service.CreateMailFromGmail(
		ctx,
		"sender@example.com",
		"Sender Name",
		"msg_123",
		"Test Subject",
		"Test Body",
		"<html>Test</html>",
	)

	if err != nil {
		t.Fatalf("CreateMailFromGmail failed: %v", err)
	}

	if mail.ID == 0 {
		t.Fatal("Mail ID is 0")
	}

	if mail.InitiatorID == 0 {
		t.Fatal("Initiator ID is 0")
	}

	if mail.Subject != "Test Subject" {
		t.Fatalf("Expected subject 'Test Subject', got '%s'", mail.Subject)
	}
}

func TestMailService_GetUnprocessedMails(t *testing.T) {
	ctx := context.Background()
	mock := db.NewMockConnection()

	// Создаём письма
	initiator, _ := mock.CreateInitiator(ctx, "Test", "test@example.com")
	mail1 := &db.Mail{InitiatorID: initiator.ID, Subject: "Mail 1", Processed: 0}
	mail2 := &db.Mail{InitiatorID: initiator.ID, Subject: "Mail 2", Processed: 1}

	mock.CreateMail(ctx, mail1)
	mock.CreateMail(ctx, mail2)

	service := NewMailService(mock)
	unprocessed, err := service.GetUnprocessedMails(ctx)

	if err != nil {
		t.Fatalf("GetUnprocessedMails failed: %v", err)
	}

	if len(unprocessed) == 0 {
		t.Fatal("Expected unprocessed mails")
	}

	for _, m := range unprocessed {
		if m.Processed != 0 {
			t.Fatalf("Expected processed=0, got %d", m.Processed)
		}
	}
}

func TestInitiatorService(t *testing.T) {
	ctx := context.Background()
	mock := db.NewMockConnection()

	service := NewInitiatorService(mock)

	t.Run("GetOrCreateInitiator", func(t *testing.T) {
		initiator, err := service.GetOrCreateInitiator(ctx, "John", "john@example.com")
		if err != nil {
			t.Fatalf("GetOrCreateInitiator failed: %v", err)
		}

		if initiator.ID == 0 {
			t.Fatal("Initiator ID is 0")
		}
	})

	t.Run("GetInitiatorByEmail", func(t *testing.T) {
		mock.CreateInitiator(ctx, "Jane", "jane@example.com")

		initiator, err := service.GetInitiatorByEmail(ctx, "jane@example.com")
		if err != nil {
			t.Fatalf("GetInitiatorByEmail failed: %v", err)
		}

		if initiator.Email != "jane@example.com" {
			t.Fatalf("Expected jane@example.com, got %s", initiator.Email)
		}
	})

	t.Run("GetInitiatorByID", func(t *testing.T) {
		created, _ := mock.CreateInitiator(ctx, "Bob", "bob@example.com")

		initiator, err := service.GetInitiatorByID(ctx, created.ID)
		if err != nil {
			t.Fatalf("GetInitiatorByID failed: %v", err)
		}

		if initiator.ID != created.ID {
			t.Fatalf("Expected ID %d, got %d", created.ID, initiator.ID)
		}
	})
}

func TestNotificationService_SendPendingOrderNotifications(t *testing.T) {
	ctx := context.Background()
	mock := db.NewMockConnection()

	// Создаём неотправленный заказ
	initiator, _ := mock.CreateInitiator(ctx, "Test", "test@example.com")
	order := &db.Order{
		InitiatorID: initiator.ID,
		DisplayName: "Test Order",
		UserMail:    "user@example.com",
		ExecMail:    "exec@example.com",
		Send:        0,
	}
	mock.CreateOrder(ctx, order)

	service := NewNotificationService(mock)
	err := service.SendPendingOrderNotifications(ctx)
	if err != nil {
		t.Fatalf("SendPendingOrderNotifications failed: %v", err)
	}

	// Проверяем, что заказ отмечен как отправленный
	updated, _ := mock.GetOrder(ctx, order.ID)
	if updated.Send != 1 {
		t.Fatalf("Expected send=1, got %d", updated.Send)
	}
}
