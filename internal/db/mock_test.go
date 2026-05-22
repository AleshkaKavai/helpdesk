package db

import (
	"context"
	"testing"
)

// TestMockConnection проверяет mock реализацию
func TestMockConnection(t *testing.T) {
	ctx := context.Background()
	mock := NewMockConnection()

	t.Run("Ping", func(t *testing.T) {
		err := mock.Ping(ctx)
		if err != nil {
			t.Fatalf("Ping failed: %v", err)
		}
	})

	t.Run("CreateInitiator", func(t *testing.T) {
		initiator, err := mock.CreateInitiator(ctx, "John Doe", "john@example.com")
		if err != nil {
			t.Fatalf("CreateInitiator failed: %v", err)
		}

		if initiator.ID == 0 {
			t.Fatal("Initiator ID is 0")
		}

		if initiator.Email != "john@example.com" {
			t.Fatalf("Expected email john@example.com, got %s", initiator.Email)
		}
	})

	t.Run("GetInitiatorByEmail", func(t *testing.T) {
		// Создаём инициатора
		_, err := mock.CreateInitiator(ctx, "Jane Doe", "jane@example.com")
		if err != nil {
			t.Fatalf("CreateInitiator failed: %v", err)
		}

		// Получаем по email
		initiator, err := mock.GetInitiatorByEmail(ctx, "jane@example.com")
		if err != nil {
			t.Fatalf("GetInitiatorByEmail failed: %v", err)
		}

		if initiator.Email != "jane@example.com" {
			t.Fatalf("Expected email jane@example.com, got %s", initiator.Email)
		}
	})

	t.Run("GetInitiator - create if not exists", func(t *testing.T) {
		initiator, err := mock.GetInitiator(ctx, "Bob Smith", "bob@example.com")
		if err != nil {
			t.Fatalf("GetInitiator failed: %v", err)
		}

		if initiator.Email != "bob@example.com" {
			t.Fatalf("Expected email bob@example.com, got %s", initiator.Email)
		}

		// Вызовем ещё раз - должно вернуть существующего
		initiator2, err := mock.GetInitiator(ctx, "Different Name", "bob@example.com")
		if err != nil {
			t.Fatalf("GetInitiator failed: %v", err)
		}

		if initiator.ID != initiator2.ID {
			t.Fatal("Expected same initiator ID")
		}
	})

	t.Run("CreateOrder", func(t *testing.T) {
		initiator, _ := mock.CreateInitiator(ctx, "Order User", "order@example.com")

		order := &Order{
			InitiatorID: initiator.ID,
			DisplayName: "Test Order",
			Subject:     "Test Subject",
			Send:        0,
		}

		result, err := mock.CreateOrder(ctx, order)
		if err != nil {
			t.Fatalf("CreateOrder failed: %v", err)
		}

		if result.ID == 0 {
			t.Fatal("Order ID is 0")
		}

		if result.InitiatorID != initiator.ID {
			t.Fatalf("Expected initiator ID %d, got %d", initiator.ID, result.InitiatorID)
		}
	})

	t.Run("GetPendingOrders", func(t *testing.T) {
		initiator, _ := mock.CreateInitiator(ctx, "Pending User", "pending@example.com")

		// Создаём несколько заказов
		order1 := &Order{InitiatorID: initiator.ID, DisplayName: "Order 1", Send: 0}
		order2 := &Order{InitiatorID: initiator.ID, DisplayName: "Order 2", Send: 1}

		mock.CreateOrder(ctx, order1)
		mock.CreateOrder(ctx, order2)

		pending, err := mock.GetPendingOrders(ctx)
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
	})

	t.Run("CreateMail", func(t *testing.T) {
		initiator, _ := mock.CreateInitiator(ctx, "Mail User", "mail@example.com")

		mail := &Mail{
			InitiatorID: initiator.ID,
			MessageID:   "msg_123",
			Subject:     "Test Mail",
			Body:        "Test Body",
			Processed:   0,
		}

		result, err := mock.CreateMail(ctx, mail)
		if err != nil {
			t.Fatalf("CreateMail failed: %v", err)
		}

		if result.ID == 0 {
			t.Fatal("Mail ID is 0")
		}
	})

	t.Run("MarkOrderAsSent", func(t *testing.T) {
		initiator, _ := mock.CreateInitiator(ctx, "Send User", "send@example.com")
		order := &Order{InitiatorID: initiator.ID, DisplayName: "Send Order", Send: 0}
		result, _ := mock.CreateOrder(ctx, order)

		err := mock.MarkOrderAsSent(ctx, result.ID)
		if err != nil {
			t.Fatalf("MarkOrderAsSent failed: %v", err)
		}

		updated, _ := mock.GetOrder(ctx, result.ID)
		if updated.Send != 1 {
			t.Fatalf("Expected send=1, got %d", updated.Send)
		}
	})

	t.Run("Transaction", func(t *testing.T) {
		tx, err := mock.BeginTx(ctx)
		if err != nil {
			t.Fatalf("BeginTx failed: %v", err)
		}

		initiator, err := tx.CreateInitiator(ctx, "Tx User", "tx@example.com")
		if err != nil {
			t.Fatalf("CreateInitiator in tx failed: %v", err)
		}

		err = tx.Commit()
		if err != nil {
			t.Fatalf("Commit failed: %v", err)
		}

		if initiator.ID == 0 {
			t.Fatal("Transaction initiator ID is 0")
		}
	})

	t.Run("Error handling - ShouldFailPing", func(t *testing.T) {
		mock.ShouldFailPing = true
		err := mock.Ping(ctx)
		if err == nil {
			t.Fatal("Expected error when ShouldFailPing is true")
		}
		mock.ShouldFailPing = false
	})

	t.Run("Error handling - ShouldFailCreate", func(t *testing.T) {
		mock.ShouldFailCreate = true
		_, err := mock.CreateInitiator(ctx, "Fail", "fail@example.com")
		if err == nil {
			t.Fatal("Expected error when ShouldFailCreate is true")
		}
		mock.ShouldFailCreate = false
	})
}

// BenchmarkMockConnection бенчмарк для mock
func BenchmarkMockConnection(b *testing.B) {
	ctx := context.Background()
	mock := NewMockConnection()

	b.Run("CreateInitiator", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			mock.CreateInitiator(ctx, "Benchmark User", "bench@example.com")
		}
	})

	b.Run("GetInitiatorByEmail", func(b *testing.B) {
		mock.CreateInitiator(ctx, "Benchmark", "bench2@example.com")
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			mock.GetInitiatorByEmail(ctx, "bench2@example.com")
		}
	})

	b.Run("CreateOrder", func(b *testing.B) {
		initiator, _ := mock.CreateInitiator(ctx, "Bench", "bench3@example.com")
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			mock.CreateOrder(ctx, &Order{
				InitiatorID: initiator.ID,
				DisplayName: "Bench Order",
				Send:        0,
			})
		}
	})
}
