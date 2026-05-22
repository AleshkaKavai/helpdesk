package db

import (
	"context"
	"io"
	"time"
)

// Connection представляет интерфейс подключения к БД
// Имплементирует io.Closer для корректного управления ресурсами
type Connection interface {
	io.Closer

	// Ping проверяет доступность БД
	Ping(ctx context.Context) error

	// Initiator методы
	GetInitiator(ctx context.Context, fullname, email string) (*Initiator, error)
	GetInitiatorByID(ctx context.Context, id int64) (*Initiator, error)
	GetInitiatorByEmail(ctx context.Context, email string) (*Initiator, error)
	CreateInitiator(ctx context.Context, fullname, email string) (*Initiator, error)

	// Order методы
	GetOrder(ctx context.Context, id int64) (*Order, error)
	GetOrders(ctx context.Context, filters OrderFilters) ([]*Order, error)
	GetPendingOrders(ctx context.Context) ([]*Order, error)
	UpdateOrder(ctx context.Context, order *Order) error
	CreateOrder(ctx context.Context, order *Order) (*Order, error)
	MarkOrderAsSent(ctx context.Context, orderID int64) error

	// Mail методы
	GetMail(ctx context.Context, id int64) (*Mail, error)
	GetMails(ctx context.Context, filters MailFilters) ([]*Mail, error)
	CreateMail(ctx context.Context, mail *Mail) (*Mail, error)
	UpdateMail(ctx context.Context, mail *Mail) error
	MarkMailAsProcessed(ctx context.Context, mailID int64) error

	// Query методы (для миграции и кастомных запросов)
	ExecuteQuery(ctx context.Context, query string, args ...interface{}) (map[string]interface{}, error)
	QueryRow(ctx context.Context, query string, args ...interface{}) (map[string]interface{}, error)
	QueryRows(ctx context.Context, query string, args ...interface{}) ([]map[string]interface{}, error)
}

// Repository представляет репозиторий для работы с БД
type Repository interface {
	Connection

	// Транзакции
	BeginTx(ctx context.Context) (Transaction, error)
}

// Transaction представляет транзакцию в БД
type Transaction interface {
	Commit() error
	Rollback() error

	// Методы аналогичны Connection
	GetInitiator(ctx context.Context, fullname, email string) (*Initiator, error)
	GetInitiatorByID(ctx context.Context, id int64) (*Initiator, error)
	GetInitiatorByEmail(ctx context.Context, email string) (*Initiator, error)
	CreateInitiator(ctx context.Context, fullname, email string) (*Initiator, error)
	GetOrder(ctx context.Context, id int64) (*Order, error)
	GetOrders(ctx context.Context, filters OrderFilters) ([]*Order, error)
	UpdateOrder(ctx context.Context, order *Order) error
	CreateOrder(ctx context.Context, order *Order) (*Order, error)
	MarkOrderAsSent(ctx context.Context, orderID int64) error
	GetMail(ctx context.Context, id int64) (*Mail, error)
	GetMails(ctx context.Context, filters MailFilters) ([]*Mail, error)
	CreateMail(ctx context.Context, mail *Mail) (*Mail, error)
	UpdateMail(ctx context.Context, mail *Mail) error
	MarkMailAsProcessed(ctx context.Context, mailID int64) error
	ExecuteQuery(ctx context.Context, query string, args ...interface{}) (map[string]interface{}, error)
	QueryRow(ctx context.Context, query string, args ...interface{}) (map[string]interface{}, error)
	QueryRows(ctx context.Context, query string, args ...interface{}) ([]map[string]interface{}, error)
}

// === Модели данных ===

// Initiator представляет инициатора заявки (автора письма)
type Initiator struct {
	ID       int64     `json:"id"`
	FullName string    `json:"fullname"`
	Email    string    `json:"email"`
	Created  time.Time `json:"created"`
	Updated  time.Time `json:"updated"`
}

// Order представляет заказ/задачу
type Order struct {
	ID          int64     `json:"id"`
	ClaimID     int64     `json:"claim_id"`
	InitiatorID int64     `json:"initiator_id"`
	DisplayName string    `json:"displayname"`
	Comment     string    `json:"comment"`
	Subject     string    `json:"subject"`
	UserMail    string    `json:"user_mail"`
	ExecMail    string    `json:"exec_mail"`
	Send        int       `json:"send"` // 0 = не отправлено, 1 = отправлено
	Created     time.Time `json:"created"`
	Updated     time.Time `json:"updated"`
}

// Mail представляет письмо из Gmail
type Mail struct {
	ID          int64     `json:"id"`
	MessageID   string    `json:"message_id"`
	InitiatorID int64     `json:"initiator_id"`
	Subject     string    `json:"subject"`
	Body        string    `json:"body"`
	HTMLBody    string    `json:"html_body"`
	Attachments string    `json:"attachments"` // JSON строка
	Processed   int       `json:"processed"`   // 0 = не обработано, 1 = обработано
	Created     time.Time `json:"created"`
	Updated     time.Time `json:"updated"`
}

// Ticket представляет задачу/письмо в системе (для совместимости)
type Ticket struct {
	ID        int
	Email     string
	Subject   string
	Body      string
	Status    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// OrderFilters фильтры для поиска заказов
type OrderFilters struct {
	InitiatorID *int64
	Status      *int
	FromDate    *time.Time
	ToDate      *time.Time
	Limit       int
	Offset      int
}

// MailFilters фильтры для поиска писем
type MailFilters struct {
	InitiatorID *int64
	Processed   *int
	FromDate    *time.Time
	ToDate      *time.Time
	Limit       int
	Offset      int
}

// TicketRepository для совместимости
type TicketRepository interface{}

// OrderRepository для совместимости
type OrderRepository interface{}

// MailRepository для совместимости
type MailRepository interface{}
