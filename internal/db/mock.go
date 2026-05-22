package db

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// MockConnection представляет mock реализацию Connection для тестирования
type MockConnection struct {
	mu         sync.RWMutex
	initiators map[int64]*Initiator
	orders     map[int64]*Order
	mails      map[int64]*Mail
	nextID     int64

	// Для контроля ошибок в тестах
	ShouldFailPing   bool
	ShouldFailGet    bool
	ShouldFailCreate bool
	ShouldFailUpdate bool
}

// NewMockConnection создаёт новый mock
func NewMockConnection() *MockConnection {
	return &MockConnection{
		initiators: make(map[int64]*Initiator),
		orders:     make(map[int64]*Order),
		mails:      make(map[int64]*Mail),
		nextID:     1,
	}
}

// === Base методы ===

func (mc *MockConnection) Ping(ctx context.Context) error {
	if mc.ShouldFailPing {
		return fmt.Errorf("mock ping failed")
	}
	return nil
}

func (mc *MockConnection) Close() error {
	return nil
}

// === Initiator методы ===

func (mc *MockConnection) GetInitiator(ctx context.Context, fullname, email string) (*Initiator, error) {
	if mc.ShouldFailGet {
		return nil, fmt.Errorf("mock get failed")
	}

	initiator, err := mc.GetInitiatorByEmail(ctx, email)
	if err == nil {
		return initiator, nil
	}

	return mc.CreateInitiator(ctx, fullname, email)
}

func (mc *MockConnection) GetInitiatorByID(ctx context.Context, id int64) (*Initiator, error) {
	mc.mu.RLock()
	defer mc.mu.RUnlock()

	if mc.ShouldFailGet {
		return nil, fmt.Errorf("mock get failed")
	}

	initiator, ok := mc.initiators[id]
	if !ok {
		return nil, fmt.Errorf("initiator not found")
	}

	return initiator, nil
}

func (mc *MockConnection) GetInitiatorByEmail(ctx context.Context, email string) (*Initiator, error) {
	mc.mu.RLock()
	defer mc.mu.RUnlock()

	if mc.ShouldFailGet {
		return nil, fmt.Errorf("mock get failed")
	}

	for _, initiator := range mc.initiators {
		if initiator.Email == email {
			return initiator, nil
		}
	}

	return nil, fmt.Errorf("initiator not found")
}

func (mc *MockConnection) CreateInitiator(ctx context.Context, fullname, email string) (*Initiator, error) {
	mc.mu.Lock()
	defer mc.mu.Unlock()

	if mc.ShouldFailCreate {
		return nil, fmt.Errorf("mock create failed")
	}

	initiator := &Initiator{
		ID:       mc.nextID,
		FullName: fullname,
		Email:    email,
		Created:  time.Now(),
		Updated:  time.Now(),
	}

	mc.nextID++
	mc.initiators[initiator.ID] = initiator

	return initiator, nil
}

// === Order методы ===

func (mc *MockConnection) GetOrder(ctx context.Context, id int64) (*Order, error) {
	mc.mu.RLock()
	defer mc.mu.RUnlock()

	if mc.ShouldFailGet {
		return nil, fmt.Errorf("mock get failed")
	}

	order, ok := mc.orders[id]
	if !ok {
		return nil, fmt.Errorf("order not found")
	}

	return order, nil
}

func (mc *MockConnection) GetOrders(ctx context.Context, filters OrderFilters) ([]*Order, error) {
	mc.mu.RLock()
	defer mc.mu.RUnlock()

	if mc.ShouldFailGet {
		return nil, fmt.Errorf("mock get failed")
	}

	var result []*Order
	for _, order := range mc.orders {
		if filters.Status != nil && order.Send != *filters.Status {
			continue
		}
		if filters.InitiatorID != nil && order.InitiatorID != *filters.InitiatorID {
			continue
		}
		result = append(result, order)
	}

	return result, nil
}

func (mc *MockConnection) GetPendingOrders(ctx context.Context) ([]*Order, error) {
	status := 0
	return mc.GetOrders(ctx, OrderFilters{Status: &status})
}

func (mc *MockConnection) UpdateOrder(ctx context.Context, order *Order) error {
	mc.mu.Lock()
	defer mc.mu.Unlock()

	if mc.ShouldFailUpdate {
		return fmt.Errorf("mock update failed")
	}

	_, ok := mc.orders[order.ID]
	if !ok {
		return fmt.Errorf("order not found")
	}

	order.Updated = time.Now()
	mc.orders[order.ID] = order

	return nil
}

func (mc *MockConnection) CreateOrder(ctx context.Context, order *Order) (*Order, error) {
	mc.mu.Lock()
	defer mc.mu.Unlock()

	if mc.ShouldFailCreate {
		return nil, fmt.Errorf("mock create failed")
	}

	order.ID = mc.nextID
	order.Created = time.Now()
	order.Updated = time.Now()

	mc.nextID++
	mc.orders[order.ID] = order

	return order, nil
}

func (mc *MockConnection) MarkOrderAsSent(ctx context.Context, orderID int64) error {
	mc.mu.Lock()
	defer mc.mu.Unlock()

	order, ok := mc.orders[orderID]
	if !ok {
		return fmt.Errorf("order not found")
	}

	order.Send = 1
	order.Updated = time.Now()

	return nil
}

// === Mail методы ===

func (mc *MockConnection) GetMail(ctx context.Context, id int64) (*Mail, error) {
	mc.mu.RLock()
	defer mc.mu.RUnlock()

	if mc.ShouldFailGet {
		return nil, fmt.Errorf("mock get failed")
	}

	mail, ok := mc.mails[id]
	if !ok {
		return nil, fmt.Errorf("mail not found")
	}

	return mail, nil
}

func (mc *MockConnection) GetMails(ctx context.Context, filters MailFilters) ([]*Mail, error) {
	mc.mu.RLock()
	defer mc.mu.RUnlock()

	if mc.ShouldFailGet {
		return nil, fmt.Errorf("mock get failed")
	}

	var result []*Mail
	for _, mail := range mc.mails {
		if filters.Processed != nil && mail.Processed != *filters.Processed {
			continue
		}
		if filters.InitiatorID != nil && mail.InitiatorID != *filters.InitiatorID {
			continue
		}
		result = append(result, mail)
	}

	return result, nil
}

func (mc *MockConnection) CreateMail(ctx context.Context, mail *Mail) (*Mail, error) {
	mc.mu.Lock()
	defer mc.mu.Unlock()

	if mc.ShouldFailCreate {
		return nil, fmt.Errorf("mock create failed")
	}

	mail.ID = mc.nextID
	mail.Created = time.Now()
	mail.Updated = time.Now()

	mc.nextID++
	mc.mails[mail.ID] = mail

	return mail, nil
}

func (mc *MockConnection) UpdateMail(ctx context.Context, mail *Mail) error {
	mc.mu.Lock()
	defer mc.mu.Unlock()

	if mc.ShouldFailUpdate {
		return fmt.Errorf("mock update failed")
	}

	_, ok := mc.mails[mail.ID]
	if !ok {
		return fmt.Errorf("mail not found")
	}

	mail.Updated = time.Now()
	mc.mails[mail.ID] = mail

	return nil
}

func (mc *MockConnection) MarkMailAsProcessed(ctx context.Context, mailID int64) error {
	mc.mu.Lock()
	defer mc.mu.Unlock()

	mail, ok := mc.mails[mailID]
	if !ok {
		return fmt.Errorf("mail not found")
	}

	mail.Processed = 1
	mail.Updated = time.Now()

	return nil
}

// === Query методы ===

func (mc *MockConnection) ExecuteQuery(ctx context.Context, query string, args ...interface{}) (map[string]interface{}, error) {
	if mc.ShouldFailGet {
		return nil, fmt.Errorf("mock query failed")
	}

	return map[string]interface{}{
		"rows_affected": 1,
	}, nil
}

func (mc *MockConnection) QueryRow(ctx context.Context, query string, args ...interface{}) (map[string]interface{}, error) {
	if mc.ShouldFailGet {
		return nil, fmt.Errorf("mock query failed")
	}

	return map[string]interface{}{
		"test": "data",
	}, nil
}

func (mc *MockConnection) QueryRows(ctx context.Context, query string, args ...interface{}) ([]map[string]interface{}, error) {
	if mc.ShouldFailGet {
		return nil, fmt.Errorf("mock query failed")
	}

	return []map[string]interface{}{
		{"test": "data"},
	}, nil
}

// === Transaction методы ===

func (mc *MockConnection) BeginTx(ctx context.Context) (Transaction, error) {
	return &MockTransaction{
		conn: mc,
	}, nil
}

// === MockTransaction ===

type MockTransaction struct {
	conn *MockConnection
}

func (mt *MockTransaction) Commit() error {
	return nil
}

func (mt *MockTransaction) Rollback() error {
	return nil
}

func (mt *MockTransaction) GetInitiator(ctx context.Context, fullname, email string) (*Initiator, error) {
	return mt.conn.GetInitiator(ctx, fullname, email)
}

func (mt *MockTransaction) GetInitiatorByID(ctx context.Context, id int64) (*Initiator, error) {
	return mt.conn.GetInitiatorByID(ctx, id)
}

func (mt *MockTransaction) GetInitiatorByEmail(ctx context.Context, email string) (*Initiator, error) {
	return mt.conn.GetInitiatorByEmail(ctx, email)
}

func (mt *MockTransaction) CreateInitiator(ctx context.Context, fullname, email string) (*Initiator, error) {
	return mt.conn.CreateInitiator(ctx, fullname, email)
}

func (mt *MockTransaction) GetOrder(ctx context.Context, id int64) (*Order, error) {
	return mt.conn.GetOrder(ctx, id)
}

func (mt *MockTransaction) GetOrders(ctx context.Context, filters OrderFilters) ([]*Order, error) {
	return mt.conn.GetOrders(ctx, filters)
}

func (mt *MockTransaction) UpdateOrder(ctx context.Context, order *Order) error {
	return mt.conn.UpdateOrder(ctx, order)
}

func (mt *MockTransaction) CreateOrder(ctx context.Context, order *Order) (*Order, error) {
	return mt.conn.CreateOrder(ctx, order)
}

func (mt *MockTransaction) MarkOrderAsSent(ctx context.Context, orderID int64) error {
	return mt.conn.MarkOrderAsSent(ctx, orderID)
}

func (mt *MockTransaction) GetMail(ctx context.Context, id int64) (*Mail, error) {
	return mt.conn.GetMail(ctx, id)
}

func (mt *MockTransaction) GetMails(ctx context.Context, filters MailFilters) ([]*Mail, error) {
	return mt.conn.GetMails(ctx, filters)
}

func (mt *MockTransaction) CreateMail(ctx context.Context, mail *Mail) (*Mail, error) {
	return mt.conn.CreateMail(ctx, mail)
}

func (mt *MockTransaction) UpdateMail(ctx context.Context, mail *Mail) error {
	return mt.conn.UpdateMail(ctx, mail)
}

func (mt *MockTransaction) MarkMailAsProcessed(ctx context.Context, mailID int64) error {
	return mt.conn.MarkMailAsProcessed(ctx, mailID)
}

func (mt *MockTransaction) ExecuteQuery(ctx context.Context, query string, args ...interface{}) (map[string]interface{}, error) {
	return mt.conn.ExecuteQuery(ctx, query, args...)
}

func (mt *MockTransaction) QueryRow(ctx context.Context, query string, args ...interface{}) (map[string]interface{}, error) {
	return mt.conn.QueryRow(ctx, query, args...)
}

func (mt *MockTransaction) QueryRows(ctx context.Context, query string, args ...interface{}) ([]map[string]interface{}, error) {
	return mt.conn.QueryRows(ctx, query, args...)
}
