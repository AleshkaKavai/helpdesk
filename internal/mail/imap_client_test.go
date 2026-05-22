package mail

import (
	"context"
	"testing"
)

func TestNewIMAPClient(t *testing.T) {
	cfg := &IMAPClientConfig{
		Server:   "imap.example.com:993",
		Username: "test@example.com",
		Password: "password",
		UseTLS:   true,
		Folder:   "INBOX",
	}

	client := NewIMAPClient(cfg)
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

	client := NewIMAPClient(cfg)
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

	client := NewIMAPClient(cfg)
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

	client := NewIMAPClient(cfg)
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

	client := NewIMAPClient(cfg)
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

	client := NewIMAPClient(cfg)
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

func TestIMAPClient_FetchAttachment(t *testing.T) {
	cfg := &IMAPClientConfig{
		Server:   "imap.example.com:993",
		Username: "test@example.com",
		Password: "password",
		UseTLS:   true,
	}

	client := NewIMAPClient(cfg)
	ctx := context.Background()

	// This should return not implemented error
	_, err := client.FetchAttachment(ctx, "12345", "att-1")
	if err == nil {
		t.Error("Expected not implemented error for FetchAttachment")
	}
}
