package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	_ "github.com/nakagami/firebirdsql"
)

// FirebirdConnection представляет подключение к Firebird БД
type FirebirdConnection struct {
	db *sql.DB
}

// NewFirebirdConnection создаёт новое подключение к Firebird
func NewFirebirdConnection(connStr string) (*FirebirdConnection, error) {
	db, err := sql.Open("firebirdsql", connStr)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Проверяем соединение
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	// Настройка параметров подключения
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	return &FirebirdConnection{db: db}, nil
}

// Ping проверяет доступность БД
func (fc *FirebirdConnection) Ping(ctx context.Context) error {
	return fc.db.PingContext(ctx)
}

// Close закрывает соединение
func (fc *FirebirdConnection) Close() error {
	return fc.db.Close()
}

// === Initiator методы ===

// GetInitiator получает инициатора или создаёт нового
func (fc *FirebirdConnection) GetInitiator(ctx context.Context, fullname, email string) (*Initiator, error) {
	email = strings.ToLower(strings.TrimSpace(email))

	// Проверяем, существует ли уже
	initiator, err := fc.GetInitiatorByEmail(ctx, email)
	if err == nil {
		return initiator, nil
	}

	// Создаём нового
	return fc.CreateInitiator(ctx, fullname, email)
}

// GetInitiatorByID получает инициатора по ID
func (fc *FirebirdConnection) GetInitiatorByID(ctx context.Context, id int64) (*Initiator, error) {
	initiator := &Initiator{}
	err := fc.db.QueryRowContext(ctx, `
		SELECT id, fullname, email, created, updated
		FROM initiator
		WHERE id = ?
	`, id).Scan(&initiator.ID, &initiator.FullName, &initiator.Email, &initiator.Created, &initiator.Updated)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("initiator not found: %w", err)
		}
		return nil, fmt.Errorf("failed to get initiator: %w", err)
	}

	return initiator, nil
}

// GetInitiatorByEmail получает инициатора по email
func (fc *FirebirdConnection) GetInitiatorByEmail(ctx context.Context, email string) (*Initiator, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	initiator := &Initiator{}

	err := fc.db.QueryRowContext(ctx, `
		SELECT id, fullname, email, created, updated
		FROM initiator
		WHERE LOWER(email) = ?
	`, email).Scan(&initiator.ID, &initiator.FullName, &initiator.Email, &initiator.Created, &initiator.Updated)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("initiator not found: %w", err)
		}
		return nil, fmt.Errorf("failed to get initiator: %w", err)
	}

	return initiator, nil
}

// CreateInitiator создаёт нового инициатора
func (fc *FirebirdConnection) CreateInitiator(ctx context.Context, fullname, email string) (*Initiator, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	fullname = strings.TrimSpace(fullname)

	initiator := &Initiator{
		FullName: fullname,
		Email:    email,
		Created:  time.Now(),
		Updated:  time.Now(),
	}

	err := fc.db.QueryRowContext(ctx, `
		INSERT INTO initiator (fullname, email, created, updated)
		VALUES (?, ?, ?, ?)
		RETURNING id
	`, fullname, email, initiator.Created, initiator.Updated).Scan(&initiator.ID)

	if err != nil {
		return nil, fmt.Errorf("failed to create initiator: %w", err)
	}

	return initiator, nil
}

// === Order методы ===

// GetOrder получает заказ по ID
func (fc *FirebirdConnection) GetOrder(ctx context.Context, id int64) (*Order, error) {
	order := &Order{}
	err := fc.db.QueryRowContext(ctx, `
		SELECT id, claim_id, initiator_id, displayname, comment, subject, 
		       user_mail, exec_mail, send, created, updated
		FROM orders
		WHERE id = ?
	`, id).Scan(&order.ID, &order.ClaimID, &order.InitiatorID, &order.DisplayName,
		&order.Comment, &order.Subject, &order.UserMail, &order.ExecMail,
		&order.Send, &order.Created, &order.Updated)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("order not found: %w", err)
		}
		return nil, fmt.Errorf("failed to get order: %w", err)
	}

	return order, nil
}

// GetOrders получает список заказов с фильтрами
func (fc *FirebirdConnection) GetOrders(ctx context.Context, filters OrderFilters) ([]*Order, error) {
	query := `
		SELECT id, claim_id, initiator_id, displayname, comment, subject,
		       user_mail, exec_mail, send, created, updated
		FROM orders
		WHERE 1=1
	`
	var args []interface{}

	if filters.InitiatorID != nil {
		query += " AND initiator_id = ?"
		args = append(args, *filters.InitiatorID)
	}

	if filters.Status != nil {
		query += " AND send = ?"
		args = append(args, *filters.Status)
	}

	if filters.FromDate != nil {
		query += " AND created >= ?"
		args = append(args, *filters.FromDate)
	}

	if filters.ToDate != nil {
		query += " AND created <= ?"
		args = append(args, *filters.ToDate)
	}

	query += " ORDER BY created DESC"

	if filters.Limit > 0 {
		query += " ROWS ? TO ?"
		args = append(args, filters.Offset+1, filters.Offset+filters.Limit)
	}

	rows, err := fc.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query orders: %w", err)
	}
	defer rows.Close()

	var orders []*Order
	for rows.Next() {
		order := &Order{}
		err := rows.Scan(&order.ID, &order.ClaimID, &order.InitiatorID, &order.DisplayName,
			&order.Comment, &order.Subject, &order.UserMail, &order.ExecMail,
			&order.Send, &order.Created, &order.Updated)
		if err != nil {
			return nil, fmt.Errorf("failed to scan order: %w", err)
		}
		orders = append(orders, order)
	}

	return orders, rows.Err()
}

// GetPendingOrders получает заказы, которые не отправлены (send=0)
func (fc *FirebirdConnection) GetPendingOrders(ctx context.Context) ([]*Order, error) {
	status := 0
	return fc.GetOrders(ctx, OrderFilters{Status: &status})
}

// UpdateOrder обновляет заказ
func (fc *FirebirdConnection) UpdateOrder(ctx context.Context, order *Order) error {
	order.Updated = time.Now()

	_, err := fc.db.ExecContext(ctx, `
		UPDATE orders
		SET claim_id = ?, initiator_id = ?, displayname = ?, comment = ?,
		    subject = ?, user_mail = ?, exec_mail = ?, send = ?, updated = ?
		WHERE id = ?
	`, order.ClaimID, order.InitiatorID, order.DisplayName, order.Comment,
		order.Subject, order.UserMail, order.ExecMail, order.Send, order.Updated, order.ID)

	if err != nil {
		return fmt.Errorf("failed to update order: %w", err)
	}

	return nil
}

// CreateOrder создаёт новый заказ
func (fc *FirebirdConnection) CreateOrder(ctx context.Context, order *Order) (*Order, error) {
	order.Created = time.Now()
	order.Updated = time.Now()

	err := fc.db.QueryRowContext(ctx, `
		INSERT INTO orders (claim_id, initiator_id, displayname, comment, subject,
		                     user_mail, exec_mail, send, created, updated)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		RETURNING id
	`, order.ClaimID, order.InitiatorID, order.DisplayName, order.Comment,
		order.Subject, order.UserMail, order.ExecMail, order.Send,
		order.Created, order.Updated).Scan(&order.ID)

	if err != nil {
		return nil, fmt.Errorf("failed to create order: %w", err)
	}

	return order, nil
}

// MarkOrderAsSent отмечает заказ как отправленный
func (fc *FirebirdConnection) MarkOrderAsSent(ctx context.Context, orderID int64) error {
	_, err := fc.db.ExecContext(ctx, `
		UPDATE orders
		SET send = 1, updated = ?
		WHERE id = ?
	`, time.Now(), orderID)

	if err != nil {
		return fmt.Errorf("failed to mark order as sent: %w", err)
	}

	return nil
}

// === Mail методы ===

// GetMail получает письмо по ID
func (fc *FirebirdConnection) GetMail(ctx context.Context, id int64) (*Mail, error) {
	mail := &Mail{}
	err := fc.db.QueryRowContext(ctx, `
		SELECT id, message_id, initiator_id, subject, body, html_body,
		       attachments, processed, created, updated
		FROM mail
		WHERE id = ?
	`, id).Scan(&mail.ID, &mail.MessageID, &mail.InitiatorID, &mail.Subject,
		&mail.Body, &mail.HTMLBody, &mail.Attachments, &mail.Processed,
		&mail.Created, &mail.Updated)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("mail not found: %w", err)
		}
		return nil, fmt.Errorf("failed to get mail: %w", err)
	}

	return mail, nil
}

// GetMails получает письма с фильтрами
func (fc *FirebirdConnection) GetMails(ctx context.Context, filters MailFilters) ([]*Mail, error) {
	query := `
		SELECT id, message_id, initiator_id, subject, body, html_body,
		       attachments, processed, created, updated
		FROM mail
		WHERE 1=1
	`
	var args []interface{}

	if filters.InitiatorID != nil {
		query += " AND initiator_id = ?"
		args = append(args, *filters.InitiatorID)
	}

	if filters.Processed != nil {
		query += " AND processed = ?"
		args = append(args, *filters.Processed)
	}

	if filters.FromDate != nil {
		query += " AND created >= ?"
		args = append(args, *filters.FromDate)
	}

	if filters.ToDate != nil {
		query += " AND created <= ?"
		args = append(args, *filters.ToDate)
	}

	query += " ORDER BY created DESC"

	if filters.Limit > 0 {
		query += " ROWS ? TO ?"
		args = append(args, filters.Offset+1, filters.Offset+filters.Limit)
	}

	rows, err := fc.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query mails: %w", err)
	}
	defer rows.Close()

	var mails []*Mail
	for rows.Next() {
		mail := &Mail{}
		err := rows.Scan(&mail.ID, &mail.MessageID, &mail.InitiatorID, &mail.Subject,
			&mail.Body, &mail.HTMLBody, &mail.Attachments, &mail.Processed,
			&mail.Created, &mail.Updated)
		if err != nil {
			return nil, fmt.Errorf("failed to scan mail: %w", err)
		}
		mails = append(mails, mail)
	}

	return mails, rows.Err()
}

// CreateMail создаёт новое письмо
func (fc *FirebirdConnection) CreateMail(ctx context.Context, mail *Mail) (*Mail, error) {
	mail.Created = time.Now()
	mail.Updated = time.Now()

	err := fc.db.QueryRowContext(ctx, `
		INSERT INTO mail (message_id, initiator_id, subject, body, html_body,
		                   attachments, processed, created, updated)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		RETURNING id
	`, mail.MessageID, mail.InitiatorID, mail.Subject, mail.Body, mail.HTMLBody,
		mail.Attachments, mail.Processed, mail.Created, mail.Updated).Scan(&mail.ID)

	if err != nil {
		return nil, fmt.Errorf("failed to create mail: %w", err)
	}

	return mail, nil
}

// UpdateMail обновляет письмо
func (fc *FirebirdConnection) UpdateMail(ctx context.Context, mail *Mail) error {
	mail.Updated = time.Now()

	_, err := fc.db.ExecContext(ctx, `
		UPDATE mail
		SET message_id = ?, initiator_id = ?, subject = ?, body = ?, html_body = ?,
		    attachments = ?, processed = ?, updated = ?
		WHERE id = ?
	`, mail.MessageID, mail.InitiatorID, mail.Subject, mail.Body, mail.HTMLBody,
		mail.Attachments, mail.Processed, mail.Updated, mail.ID)

	if err != nil {
		return fmt.Errorf("failed to update mail: %w", err)
	}

	return nil
}

// MarkMailAsProcessed отмечает письмо как обработанное
func (fc *FirebirdConnection) MarkMailAsProcessed(ctx context.Context, mailID int64) error {
	_, err := fc.db.ExecContext(ctx, `
		UPDATE mail
		SET processed = 1, updated = ?
		WHERE id = ?
	`, time.Now(), mailID)

	if err != nil {
		return fmt.Errorf("failed to mark mail as processed: %w", err)
	}

	return nil
}

// === Query методы (для миграции) ===

// ExecuteQuery выполняет произвольный SQL запрос (INSERT, UPDATE, DELETE)
func (fc *FirebirdConnection) ExecuteQuery(ctx context.Context, query string, args ...interface{}) (map[string]interface{}, error) {
	result := make(map[string]interface{})

	res, err := fc.db.ExecContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to execute query: %w", err)
	}

	lastID, err := res.LastInsertId()
	if err == nil {
		result["last_id"] = lastID
	}

	rowsAffected, err := res.RowsAffected()
	if err == nil {
		result["rows_affected"] = rowsAffected
	}

	return result, nil
}

// QueryRow выполняет запрос, возвращающий одну строку
func (fc *FirebirdConnection) QueryRow(ctx context.Context, query string, args ...interface{}) (map[string]interface{}, error) {
	rows, err := fc.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query: %w", err)
	}
	defer rows.Close()

	if !rows.Next() {
		return nil, sql.ErrNoRows
	}

	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("failed to get columns: %w", err)
	}

	values := make([]interface{}, len(columns))
	valuePtrs := make([]interface{}, len(columns))
	for i := range columns {
		valuePtrs[i] = &values[i]
	}

	if err := rows.Scan(valuePtrs...); err != nil {
		return nil, fmt.Errorf("failed to scan row: %w", err)
	}

	result := make(map[string]interface{})
	for i, col := range columns {
		result[col] = values[i]
	}

	return result, nil
}

// QueryRows выполняет запрос, возвращающий множество строк
func (fc *FirebirdConnection) QueryRows(ctx context.Context, query string, args ...interface{}) ([]map[string]interface{}, error) {
	rows, err := fc.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query: %w", err)
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("failed to get columns: %w", err)
	}

	var result []map[string]interface{}
	for rows.Next() {
		values := make([]interface{}, len(columns))
		valuePtrs := make([]interface{}, len(columns))
		for i := range columns {
			valuePtrs[i] = &values[i]
		}

		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}

		row := make(map[string]interface{})
		for i, col := range columns {
			row[col] = values[i]
		}
		result = append(result, row)
	}

	return result, rows.Err()
}

// === Transaction методы ===

// FirebirdTransaction представляет транзакцию в Firebird
type FirebirdTransaction struct {
	tx *sql.Tx
}

// BeginTx начинает новую транзакцию
func (fc *FirebirdConnection) BeginTx(ctx context.Context) (Transaction, error) {
	tx, err := fc.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	return &FirebirdTransaction{tx: tx}, nil
}

// Commit коммитит транзакцию
func (ft *FirebirdTransaction) Commit() error {
	return ft.tx.Commit()
}

// Rollback откатывает транзакцию
func (ft *FirebirdTransaction) Rollback() error {
	return ft.tx.Rollback()
}

// Методы для транзакции (реализуем как в Connection)
func (ft *FirebirdTransaction) GetInitiator(ctx context.Context, fullname, email string) (*Initiator, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	initiator, err := ft.GetInitiatorByEmail(ctx, email)
	if err == nil {
		return initiator, nil
	}
	return ft.CreateInitiator(ctx, fullname, email)
}

func (ft *FirebirdTransaction) GetInitiatorByID(ctx context.Context, id int64) (*Initiator, error) {
	initiator := &Initiator{}
	err := ft.tx.QueryRowContext(ctx, `
		SELECT id, fullname, email, created, updated
		FROM initiator
		WHERE id = ?
	`, id).Scan(&initiator.ID, &initiator.FullName, &initiator.Email, &initiator.Created, &initiator.Updated)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("initiator not found: %w", err)
		}
		return nil, fmt.Errorf("failed to get initiator: %w", err)
	}

	return initiator, nil
}

func (ft *FirebirdTransaction) GetInitiatorByEmail(ctx context.Context, email string) (*Initiator, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	initiator := &Initiator{}

	err := ft.tx.QueryRowContext(ctx, `
		SELECT id, fullname, email, created, updated
		FROM initiator
		WHERE LOWER(email) = ?
	`, email).Scan(&initiator.ID, &initiator.FullName, &initiator.Email, &initiator.Created, &initiator.Updated)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("initiator not found: %w", err)
		}
		return nil, fmt.Errorf("failed to get initiator: %w", err)
	}

	return initiator, nil
}

func (ft *FirebirdTransaction) CreateInitiator(ctx context.Context, fullname, email string) (*Initiator, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	fullname = strings.TrimSpace(fullname)

	initiator := &Initiator{
		FullName: fullname,
		Email:    email,
		Created:  time.Now(),
		Updated:  time.Now(),
	}

	err := ft.tx.QueryRowContext(ctx, `
		INSERT INTO initiator (fullname, email, created, updated)
		VALUES (?, ?, ?, ?)
		RETURNING id
	`, fullname, email, initiator.Created, initiator.Updated).Scan(&initiator.ID)

	if err != nil {
		return nil, fmt.Errorf("failed to create initiator: %w", err)
	}

	return initiator, nil
}

func (ft *FirebirdTransaction) GetOrders(ctx context.Context, filters OrderFilters) ([]*Order, error) {
	query := `
		SELECT id, claim_id, initiator_id, displayname, comment, subject,
		       user_mail, exec_mail, send, created, updated
		FROM orders
		WHERE 1=1
	`
	var args []interface{}

	if filters.InitiatorID != nil {
		query += " AND initiator_id = ?"
		args = append(args, *filters.InitiatorID)
	}

	if filters.Status != nil {
		query += " AND send = ?"
		args = append(args, *filters.Status)
	}

	query += " ORDER BY created DESC"

	rows, err := ft.tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query orders: %w", err)
	}
	defer rows.Close()

	var orders []*Order
	for rows.Next() {
		order := &Order{}
		err := rows.Scan(&order.ID, &order.ClaimID, &order.InitiatorID, &order.DisplayName,
			&order.Comment, &order.Subject, &order.UserMail, &order.ExecMail,
			&order.Send, &order.Created, &order.Updated)
		if err != nil {
			return nil, fmt.Errorf("failed to scan order: %w", err)
		}
		orders = append(orders, order)
	}

	return orders, rows.Err()
}

func (ft *FirebirdTransaction) UpdateOrder(ctx context.Context, order *Order) error {
	order.Updated = time.Now()
	_, err := ft.tx.ExecContext(ctx, `
		UPDATE orders
		SET claim_id = ?, initiator_id = ?, displayname = ?, comment = ?,
		    subject = ?, user_mail = ?, exec_mail = ?, send = ?, updated = ?
		WHERE id = ?
	`, order.ClaimID, order.InitiatorID, order.DisplayName, order.Comment,
		order.Subject, order.UserMail, order.ExecMail, order.Send, order.Updated, order.ID)

	if err != nil {
		return fmt.Errorf("failed to update order: %w", err)
	}
	return nil
}

func (ft *FirebirdTransaction) CreateOrder(ctx context.Context, order *Order) (*Order, error) {
	order.Created = time.Now()
	order.Updated = time.Now()

	err := ft.tx.QueryRowContext(ctx, `
		INSERT INTO orders (claim_id, initiator_id, displayname, comment, subject,
		                     user_mail, exec_mail, send, created, updated)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		RETURNING id
	`, order.ClaimID, order.InitiatorID, order.DisplayName, order.Comment,
		order.Subject, order.UserMail, order.ExecMail, order.Send,
		order.Created, order.Updated).Scan(&order.ID)

	if err != nil {
		return nil, fmt.Errorf("failed to create order: %w", err)
	}

	return order, nil
}

func (ft *FirebirdTransaction) GetMails(ctx context.Context, filters MailFilters) ([]*Mail, error) {
	query := `
		SELECT id, message_id, initiator_id, subject, body, html_body,
		       attachments, processed, created, updated
		FROM mail
		WHERE 1=1
	`
	var args []interface{}

	if filters.InitiatorID != nil {
		query += " AND initiator_id = ?"
		args = append(args, *filters.InitiatorID)
	}

	if filters.Processed != nil {
		query += " AND processed = ?"
		args = append(args, *filters.Processed)
	}

	query += " ORDER BY created DESC"

	rows, err := ft.tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query mails: %w", err)
	}
	defer rows.Close()

	var mails []*Mail
	for rows.Next() {
		mail := &Mail{}
		err := rows.Scan(&mail.ID, &mail.MessageID, &mail.InitiatorID, &mail.Subject,
			&mail.Body, &mail.HTMLBody, &mail.Attachments, &mail.Processed,
			&mail.Created, &mail.Updated)
		if err != nil {
			return nil, fmt.Errorf("failed to scan mail: %w", err)
		}
		mails = append(mails, mail)
	}

	return mails, rows.Err()
}

func (ft *FirebirdTransaction) CreateMail(ctx context.Context, mail *Mail) (*Mail, error) {
	mail.Created = time.Now()
	mail.Updated = time.Now()

	err := ft.tx.QueryRowContext(ctx, `
		INSERT INTO mail (message_id, initiator_id, subject, body, html_body,
		                   attachments, processed, created, updated)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		RETURNING id
	`, mail.MessageID, mail.InitiatorID, mail.Subject, mail.Body, mail.HTMLBody,
		mail.Attachments, mail.Processed, mail.Created, mail.Updated).Scan(&mail.ID)

	if err != nil {
		return nil, fmt.Errorf("failed to create mail: %w", err)
	}

	return mail, nil
}

func (ft *FirebirdTransaction) ExecuteQuery(ctx context.Context, query string, args ...interface{}) (map[string]interface{}, error) {
	result := make(map[string]interface{})

	res, err := ft.tx.ExecContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to execute query: %w", err)
	}

	lastID, err := res.LastInsertId()
	if err == nil {
		result["last_id"] = lastID
	}

	rowsAffected, err := res.RowsAffected()
	if err == nil {
		result["rows_affected"] = rowsAffected
	}

	return result, nil
}

func (ft *FirebirdTransaction) GetOrder(ctx context.Context, id int64) (*Order, error) {
	order := &Order{}
	err := ft.tx.QueryRowContext(ctx, `
		SELECT id, claim_id, initiator_id, displayname, comment, subject, 
		       user_mail, exec_mail, send, created, updated
		FROM orders
		WHERE id = ?
	`, id).Scan(&order.ID, &order.ClaimID, &order.InitiatorID, &order.DisplayName,
		&order.Comment, &order.Subject, &order.UserMail, &order.ExecMail,
		&order.Send, &order.Created, &order.Updated)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("order not found: %w", err)
		}
		return nil, fmt.Errorf("failed to get order: %w", err)
	}

	return order, nil
}

func (ft *FirebirdTransaction) MarkOrderAsSent(ctx context.Context, orderID int64) error {
	_, err := ft.tx.ExecContext(ctx, `
		UPDATE orders
		SET send = 1, updated = ?
		WHERE id = ?
	`, time.Now(), orderID)

	if err != nil {
		return fmt.Errorf("failed to mark order as sent: %w", err)
	}

	return nil
}

func (ft *FirebirdTransaction) GetMail(ctx context.Context, id int64) (*Mail, error) {
	mail := &Mail{}
	err := ft.tx.QueryRowContext(ctx, `
		SELECT id, message_id, initiator_id, subject, body, html_body,
		       attachments, processed, created, updated
		FROM mail
		WHERE id = ?
	`, id).Scan(&mail.ID, &mail.MessageID, &mail.InitiatorID, &mail.Subject,
		&mail.Body, &mail.HTMLBody, &mail.Attachments, &mail.Processed,
		&mail.Created, &mail.Updated)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("mail not found: %w", err)
		}
		return nil, fmt.Errorf("failed to get mail: %w", err)
	}

	return mail, nil
}

func (ft *FirebirdTransaction) UpdateMail(ctx context.Context, mail *Mail) error {
	mail.Updated = time.Now()

	_, err := ft.tx.ExecContext(ctx, `
		UPDATE mail
		SET message_id = ?, initiator_id = ?, subject = ?, body = ?, html_body = ?,
		    attachments = ?, processed = ?, updated = ?
		WHERE id = ?
	`, mail.MessageID, mail.InitiatorID, mail.Subject, mail.Body, mail.HTMLBody,
		mail.Attachments, mail.Processed, mail.Updated, mail.ID)

	if err != nil {
		return fmt.Errorf("failed to update mail: %w", err)
	}

	return nil
}

func (ft *FirebirdTransaction) MarkMailAsProcessed(ctx context.Context, mailID int64) error {
	_, err := ft.tx.ExecContext(ctx, `
		UPDATE mail
		SET processed = 1, updated = ?
		WHERE id = ?
	`, time.Now(), mailID)

	if err != nil {
		return fmt.Errorf("failed to mark mail as processed: %w", err)
	}

	return nil
}

func (ft *FirebirdTransaction) QueryRow(ctx context.Context, query string, args ...interface{}) (map[string]interface{}, error) {
	rows, err := ft.tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query: %w", err)
	}
	defer rows.Close()

	if !rows.Next() {
		return nil, sql.ErrNoRows
	}

	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("failed to get columns: %w", err)
	}

	values := make([]interface{}, len(columns))
	valuePtrs := make([]interface{}, len(columns))
	for i := range columns {
		valuePtrs[i] = &values[i]
	}

	if err := rows.Scan(valuePtrs...); err != nil {
		return nil, fmt.Errorf("failed to scan row: %w", err)
	}

	result := make(map[string]interface{})
	for i, col := range columns {
		result[col] = values[i]
	}

	return result, nil
}

func (ft *FirebirdTransaction) QueryRows(ctx context.Context, query string, args ...interface{}) ([]map[string]interface{}, error) {
	rows, err := ft.tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query: %w", err)
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("failed to get columns: %w", err)
	}

	var result []map[string]interface{}
	for rows.Next() {
		values := make([]interface{}, len(columns))
		valuePtrs := make([]interface{}, len(columns))
		for i := range columns {
			valuePtrs[i] = &values[i]
		}

		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}

		row := make(map[string]interface{})
		for i, col := range columns {
			row[col] = values[i]
		}
		result = append(result, row)
	}

	return result, rows.Err()
}
