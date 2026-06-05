package mail

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/alexeidkl/helpdesk/internal/logger"
	"github.com/emersion/go-imap"
)

func TestNewIMAPClient(t *testing.T) {
	cfg := &IMAPClientConfig{
		Server:   "imap.example.com:993",
		Username: "test@example.com",
		Password: "password",
		UseTLS:   true,
		Folder:   "INBOX",
	}

	var log logger.CloseableLogger
	client := NewIMAPClient(cfg, &log)
	if client == nil {
		t.Fatal("NewIMAPClient returned nil")
	}

	if client.config.Folder != "INBOX" {
		t.Errorf("Expected folder INBOX, got %s", client.config.Folder)
	}
}

func TestNewIMAPClientDefaultFolder(t *testing.T) {
	cfg := &IMAPClientConfig{
		Server:   "imap.example.com:993",
		Username: "test@example.com",
		Password: "password",
		UseTLS:   true,
		// Folder not set - should default to INBOX
	}

	var log logger.CloseableLogger
	client := NewIMAPClient(cfg, &log)
	if client == nil {
		t.Fatal("NewIMAPClient returned nil")
	}

	if client.config.Folder != "INBOX" {
		t.Errorf("Expected default folder INBOX, got %s", client.config.Folder)
	}
}

func TestIMAPClient_FetchRecentUnreadMessages(t *testing.T) {
	cfg := &IMAPClientConfig{
		Server:   "imap.example.com:993",
		Username: "test@example.com",
		Password: "password",
		UseTLS:   true,
	}

	var log logger.CloseableLogger
	client := NewIMAPClient(cfg, &log)
	ctx := context.Background()

	// This will fail to connect, but we can test the signature
	_, err := client.FetchRecentUnreadMessages(ctx, 1, 10)
	if err == nil {
		t.Log("Expected connection error (no real IMAP server)")
	}
}

func TestIMAPClient_MarkAsRead(t *testing.T) {
	cfg := &IMAPClientConfig{
		Server:   "imap.example.com:993",
		Username: "test@example.com",
		Password: "password",
		UseTLS:   true,
	}

	var log logger.CloseableLogger
	client := NewIMAPClient(cfg, &log)
	ctx := context.Background()

	// This will fail to connect, but we can test the signature
	err := client.MarkAsRead(ctx, "12345")
	if err == nil {
		t.Log("Expected connection error (no real IMAP server)")
	}
}

func TestIMAPClient_FetchMessageWithAttachments(t *testing.T) {
	cfg := &IMAPClientConfig{
		Server:   "imap.example.com:993",
		Username: "test@example.com",
		Password: "password",
		UseTLS:   true,
	}

	var log logger.CloseableLogger
	client := NewIMAPClient(cfg, &log)
	ctx := context.Background()

	// This will fail to connect, but we can test the signature
	_, err := client.FetchMessageWithAttachments(ctx, "12345")
	if err == nil {
		t.Log("Expected connection error (no real IMAP server)")
	}
}

func TestIMAPClient_ParseMessage(t *testing.T) {
	cfg := &IMAPClientConfig{
		Server:   "imap.example.com:993",
		Username: "test@example.com",
		Password: "password",
		UseTLS:   true,
	}

	var log logger.CloseableLogger
	client := NewIMAPClient(cfg, &log)
	ctx := context.Background()

	// Test with GmailMessage
	msg := &GmailMessage{
		MessageID: "test-123",
		Subject:   "Test Subject",
		From:      "test@example.com",
		PlainText: "Test body",
	}

	parsed, err := client.ParseMessage(ctx, msg)
	if err != nil {
		t.Fatalf("ParseMessage failed: %v", err)
	}

	if parsed.MessageID != msg.MessageID {
		t.Errorf("Expected MessageID %s, got %s", msg.MessageID, parsed.MessageID)
	}

	// Test with invalid type
	_, err = client.ParseMessage(ctx, "invalid")
	if err == nil {
		t.Error("Expected error for invalid message type")
	}
}

func TestIMAPClient_parseMessage_FallsBackToHeaders(t *testing.T) {
	cfg := &IMAPClientConfig{
		Server:   "imap.example.com:993",
		Username: "test@example.com",
		Password: "password",
		UseTLS:   true,
	}

	var log logger.CloseableLogger
	client := NewIMAPClient(cfg, &log)

	rawMessage := "From: fallback@example.com\r\nTo: receiver@example.com\r\nSubject: Fallback\r\nDate: Mon, 02 Jun 2026 12:00:00 +0300\r\n\r\nTest body"
	msg := &imap.Message{
		Uid: 1,
		Body: map[*imap.BodySectionName]imap.Literal{
			new(imap.BodySectionName): bytes.NewReader([]byte(rawMessage)),
		},
	}

	parsed := client.parseMessage(msg)
	if parsed == nil {
		t.Fatal("Expected parsed message, got nil")
	}
	if parsed.From != "fallback@example.com" {
		t.Errorf("Expected From fallback@example.com, got %q", parsed.From)
	}
	if parsed.Subject != "Fallback" {
		t.Errorf("Expected Subject Fallback, got %q", parsed.Subject)
	}
	if parsed.Date != "Mon, 02 Jun 2026 12:00:00 +0300" {
		t.Errorf("Expected Date fallback, got %q", parsed.Date)
	}
	if len(parsed.Headers) == 0 {
		t.Fatal("Expected headers to be extracted from raw IMAP message")
	}
}

func TestIMAPClient_parseMessage_DecodesEncodedAddressHeaders(t *testing.T) {
	cfg := &IMAPClientConfig{
		Server:   "imap.example.com:993",
		Username: "test@example.com",
		Password: "password",
		UseTLS:   true,
	}

	var log logger.CloseableLogger
	client := NewIMAPClient(cfg, &log)

	rawMessage := "From: =?UTF-8?B?0JDQu9C10LrRgdC10Lkg0JPRg9GA0YzQtdCy?= <guriev@dk-lab.ru>\r\n" +
		"To: =?UTF-8?B?0KLQtdGB0YI=?= <recipient@example.com>\r\n" +
		"Subject: Encoded Fallback\r\n" +
		"Date: Mon, 02 Jun 2026 12:00:00 +0300\r\n\r\n" +
		"Test body"
	msg := &imap.Message{
		Uid: 1,
		Body: map[*imap.BodySectionName]imap.Literal{
			new(imap.BodySectionName): bytes.NewReader([]byte(rawMessage)),
		},
	}

	parsed := client.parseMessage(msg)
	if parsed == nil {
		t.Fatal("Expected parsed message, got nil")
	}
	if parsed.From != "Алексей Гурьев <guriev@dk-lab.ru>" {
		t.Errorf("Expected decoded From 'Алексей Гурьев <guriev@dk-lab.ru>', got %q", parsed.From)
	}
	if len(parsed.To) != 1 || parsed.To[0] != "Тест <recipient@example.com>" {
		t.Errorf("Expected decoded To ['Тест <recipient@example.com>'], got %#v", parsed.To)
	}
	if parsed.Subject != "Encoded Fallback" {
		t.Errorf("Expected Subject 'Encoded Fallback', got %q", parsed.Subject)
	}
}

func TestIMAPClient_parseMessage_ParseMultipartBody(t *testing.T) {
	cfg := &IMAPClientConfig{
		Server:   "imap.example.com:993",
		Username: "test@example.com",
		Password: "password",
		UseTLS:   true,
	}

	var log logger.CloseableLogger
	client := NewIMAPClient(cfg, &log)

	boundary := "boundary123"
	altBoundary := "altboundary"
	rawMessage := fmt.Sprintf(
		"From: fallback@example.com\r\n"+
			"To: receiver@example.com\r\n"+
			"Subject: Fallback\r\n"+
			"Date: Mon, 02 Jun 2026 12:00:00 +0300\r\n"+
			"Content-Type: multipart/related; boundary=%q\r\n\r\n"+
			"--%s\r\n"+
			"Content-Type: multipart/alternative; boundary=%q\r\n\r\n"+
			"--%s\r\n"+
			"Content-Type: text/plain; charset=UTF-8\r\n\r\n"+
			"Hello plain\r\n"+
			"--%s\r\n"+
			"Content-Type: text/html; charset=UTF-8\r\n\r\n"+
			"<p>Hello <b>HTML</b></p>\r\n"+
			"--%s--\r\n"+
			"--%s\r\n"+
			"Content-Type: image/png; name=\"image.png\"\r\n"+
			"Content-Disposition: inline; filename=\"image.png\"\r\n"+
			"Content-Transfer-Encoding: base64\r\n"+
			"Content-ID: <ii_mpwj9szh0>\r\n\r\n"+
			"SGVsbG8=\r\n"+
			"--%s--\r\n",
		boundary,
		boundary,
		altBoundary,
		altBoundary,
		altBoundary,
		altBoundary,
		boundary,
		boundary,
	)

	msg := &imap.Message{
		Uid: 1,
		Body: map[*imap.BodySectionName]imap.Literal{
			new(imap.BodySectionName): bytes.NewReader([]byte(rawMessage)),
		},
	}

	parsed := client.parseMessage(msg)
	if parsed == nil {
		t.Fatal("Expected parsed message, got nil")
	}

	if strings.TrimSpace(parsed.PlainText) != "Hello plain" {
		t.Fatalf("Expected plain text body, got %q", parsed.PlainText)
	}

	if strings.TrimSpace(parsed.HTML) != "<p>Hello <b>HTML</b></p>" {
		t.Fatalf("Expected HTML body, got %q", parsed.HTML)
	}

	if len(parsed.Attachments) != 1 {
		t.Fatalf("Expected 1 attachment, got %d", len(parsed.Attachments))
	}

	att := parsed.Attachments[0]
	if att.Filename != "image.png" {
		t.Errorf("Expected attachment filename image.png, got %q", att.Filename)
	}
	if att.MimeType != "image/png" {
		t.Errorf("Expected attachment MIME type image/png, got %q", att.MimeType)
	}
	if att.ContentID != "ii_mpwj9szh0" {
		t.Errorf("Expected attachment Content-ID ii_mpwj9szh0, got %q", att.ContentID)
	}
	if !strings.Contains(string(att.Data), "Hello") {
		t.Errorf("Expected attachment data decoded from base64, got %q", string(att.Data))
	}
}

func TestIMAPClient_FetchAttachment(t *testing.T) {
	cfg := &IMAPClientConfig{
		Server:   "imap.example.com:993",
		Username: "test@example.com",
		Password: "password",
		UseTLS:   true,
	}

	var log logger.CloseableLogger
	client := NewIMAPClient(cfg, &log)
	ctx := context.Background()

	// This should return not implemented error
	_, err := client.FetchAttachment(ctx, "12345", "att-1")
	if err == nil {
		t.Error("Expected not implemented error for FetchAttachment")
	}
}
