package mail

import (
	"context"
	"net/http"
	"testing"

	"google.golang.org/api/gmail/v1"
)

// MockHTTPClient для тестирования
type MockHTTPClient struct {
	doFunc func(req *http.Request) (*http.Response, error)
}

func (m *MockHTTPClient) Do(req *http.Request) (*http.Response, error) {
	if m.doFunc != nil {
		return m.doFunc(req)
	}
	return &http.Response{}, nil
}

func TestNewGmailClient(t *testing.T) {
	// We can't easily test this without a real HTTP client or mock transport
	// This test is mainly to ensure no panic and basic structure
	// In production, use a real oauth2 client from auth module

	// For now, just test that NewGmailClient handles nil gracefully
	if _, err := NewGmailClient(nil); err != nil {
		// Expected to fail without valid HTTP client
		t.Logf("NewGmailClient(nil) failed as expected: %v", err)
	}
}

func TestGmailClient_ParseMessage(t *testing.T) {
	// Create a mock Gmail client (without real HTTP transport)
	client := &GmailClient{
		service: nil, // not used in ParseMessage
		parser:  NewParser(),
	}

	ctx := context.Background()
	msg := &gmail.Message{
		Id: "test-123",
		Payload: &gmail.MessagePart{
			Headers: []*gmail.MessagePartHeader{
				{Name: "From", Value: "test@example.com"},
				{Name: "Subject", Value: "Test Subject"},
			},
			MimeType: "text/plain",
			Body: &gmail.MessagePartBody{
				Data: encodeBase64("Test message body"),
			},
		},
	}

	result, err := client.ParseMessage(ctx, msg)
	if err != nil {
		t.Fatalf("ParseMessage failed: %v", err)
	}

	if result.MessageID != "test-123" {
		t.Errorf("Expected MessageID 'test-123', got '%s'", result.MessageID)
	}

	if result.From != "test@example.com" {
		t.Errorf("Expected From 'test@example.com', got '%s'", result.From)
	}

	if result.Subject != "Test Subject" {
		t.Errorf("Expected Subject 'Test Subject', got '%s'", result.Subject)
	}
}

func TestGmailClient_ParseMessage_MultipartMessage(t *testing.T) {
	client := &GmailClient{
		service: nil,
		parser:  NewParser(),
	}

	ctx := context.Background()

	plainPart := &gmail.MessagePart{
		MimeType: "text/plain",
		Body: &gmail.MessagePartBody{
			Data: encodeBase64("Plain text content"),
		},
	}

	htmlPart := &gmail.MessagePart{
		MimeType: "text/html",
		Body: &gmail.MessagePartBody{
			Data: encodeBase64("<html><body>HTML content</body></html>"),
		},
	}

	msg := &gmail.Message{
		Id: "multipart-test",
		Payload: &gmail.MessagePart{
			Headers: []*gmail.MessagePartHeader{
				{Name: "From", Value: "sender@example.com"},
				{Name: "Subject", Value: "Multipart Test"},
			},
			MimeType: "multipart/alternative",
			Parts:    []*gmail.MessagePart{plainPart, htmlPart},
		},
	}

	result, err := client.ParseMessage(ctx, msg)
	if err != nil {
		t.Fatalf("ParseMessage failed: %v", err)
	}

	// Check that both text versions were parsed
	if result.PlainText == "" {
		t.Error("Expected PlainText, got empty string")
	}

	if result.HTML == "" {
		t.Error("Expected HTML, got empty string")
	}
}

func TestGmailClient_FetchAndParseBatch_EmptyList(t *testing.T) {
	client := &GmailClient{
		service: nil,
		parser:  NewParser(),
	}

	ctx := context.Background()
	results, err := client.FetchAndParseBatch(ctx, []string{})
	if err != nil {
		t.Fatalf("FetchAndParseBatch failed: %v", err)
	}

	if len(results) != 0 {
		t.Errorf("Expected empty results for empty input, got %d", len(results))
	}
}

func TestStripHTMLTags_EdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"multiple nested tags", "<div><p><span>text</span></p></div>", "text"},
		{"self-closing tags", "<br/> <img/> text", "  text"}, // Keeps spaces between tags
		{"unclosed tag", "<p>unclosed", "unclosed"},
		{"tag with newlines", "<p>\n  text  \n</p>", "\n  text  \n"},
		{"mixed content", "before <b>bold</b> after", "before bold after"},
		{"consecutive tags", "<h1></h1><p>content</p>", "content"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := StripHTMLTags(tt.input)
			if result != tt.expected {
				t.Errorf("Expected '%s', got '%s'", tt.expected, result)
			}
		})
	}
}

func TestNormalizeCharset_CaseSensitivity(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"lowercase", "charset=windows-1251", "charset=utf-8"},
		{"uppercase (may not work)", "CHARSET=WINDOWS-1251", "CHARSET=WINDOWS-1251"},    // not normalized
		{"mixed case (not normalized)", "charset=Windows-1251", "charset=Windows-1251"}, // case mismatch, won't be replaced
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := NormalizeCharset(tt.input)
			if result != tt.expected {
				t.Errorf("Expected '%s', got '%s'", tt.expected, result)
			}
		})
	}
}

func TestGmailClient_Integration_ParseMessage_WithAttachment(t *testing.T) {
	client := &GmailClient{
		service: nil,
		parser:  NewParser(),
	}

	ctx := context.Background()

	attachmentPart := &gmail.MessagePart{
		MimeType: "application/pdf",
		Filename: "document.pdf",
		Body:     &gmail.MessagePartBody{AttachmentId: "att-123"},
	}

	textPart := &gmail.MessagePart{
		MimeType: "text/plain",
		Body: &gmail.MessagePartBody{
			Data: encodeBase64("Message with attachment"),
		},
	}

	msg := &gmail.Message{
		Id: "with-attachment",
		Payload: &gmail.MessagePart{
			Headers: []*gmail.MessagePartHeader{
				{Name: "From", Value: "sender@example.com"},
				{Name: "Subject", Value: "With Attachment"},
			},
			MimeType: "multipart/mixed",
			Parts:    []*gmail.MessagePart{textPart, attachmentPart},
		},
	}

	result, err := client.ParseMessage(ctx, msg)
	if err != nil {
		t.Fatalf("ParseMessage failed: %v", err)
	}

	if len(result.Attachments) != 1 {
		t.Errorf("Expected 1 attachment, got %d", len(result.Attachments))
	}

	if len(result.Attachments) > 0 && result.Attachments[0].Filename != "document.pdf" {
		t.Errorf("Expected filename 'document.pdf', got '%s'", result.Attachments[0].Filename)
	}
}

// Benchmark tests
func BenchmarkGmailClient_ParseMessage(b *testing.B) {
	client := &GmailClient{
		service: nil,
		parser:  NewParser(),
	}

	ctx := context.Background()
	msg := &gmail.Message{
		Id: "bench-test",
		Payload: &gmail.MessagePart{
			Headers: []*gmail.MessagePartHeader{
				{Name: "From", Value: "test@example.com"},
				{Name: "Subject", Value: "Benchmark"},
			},
			MimeType: "text/plain",
			Body: &gmail.MessagePartBody{
				Data: encodeBase64("This is a benchmark message"),
			},
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = client.ParseMessage(ctx, msg)
	}
}

func BenchmarkNewParser(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = NewParser()
	}
}
