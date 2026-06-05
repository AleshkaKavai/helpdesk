package mail

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"google.golang.org/api/gmail/v1"
)

func TestParser_Parse_SimpleMessage(t *testing.T) {
	ctx := context.Background()
	parser := NewParser()

	// Prepare test message
	msg := &gmail.Message{
		Id: "test-id-123",
		Payload: &gmail.MessagePart{
			Headers: []*gmail.MessagePartHeader{
				{Name: "From", Value: "sender@example.com"},
				{Name: "To", Value: "recipient@example.com"},
				{Name: "Subject", Value: "Test Subject"},
				{Name: "Date", Value: "Mon, 01 Jan 2024 12:00:00 +0000"},
			},
			MimeType: "text/plain",
			Body: &gmail.MessagePartBody{
				Data: encodeBase64("Hello, this is a test message"),
			},
		},
	}

	result, err := parser.Parse(ctx, msg)
	if err != nil {
		t.Fatalf("Parse() failed: %v", err)
	}

	if result.MessageID != "test-id-123" {
		t.Errorf("Expected MessageID 'test-id-123', got '%s'", result.MessageID)
	}

	if result.From != "sender@example.com" {
		t.Errorf("Expected From 'sender@example.com', got '%s'", result.From)
	}

	if result.Subject != "Test Subject" {
		t.Errorf("Expected Subject 'Test Subject', got '%s'", result.Subject)
	}

	if !strings.Contains(result.PlainText, "Hello") {
		t.Errorf("Expected PlainText to contain 'Hello', got '%s'", result.PlainText)
	}
}

func TestParser_Parse_DecodesEncodedAddressHeaders(t *testing.T) {
	ctx := context.Background()
	parser := NewParser()

	msg := &gmail.Message{
		Id: "encoded-address-test",
		Payload: &gmail.MessagePart{
			Headers: []*gmail.MessagePartHeader{
				{Name: "From", Value: "=?UTF-8?B?0JDQu9C10LrRgdC10Lkg0JPRg9GA0YzQtdCy?= <guriev@dk-lab.ru>"},
				{Name: "To", Value: "=?UTF-8?B?0KLQtdGB0YI=?= <recipient@example.com>"},
				{Name: "Subject", Value: "Encoded Subject"},
			},
			MimeType: "text/plain",
			Body: &gmail.MessagePartBody{
				Data: encodeBase64("Hello encoded addresses"),
			},
		},
	}

	result, err := parser.Parse(ctx, msg)
	if err != nil {
		t.Fatalf("Parse() failed: %v", err)
	}

	if result.From != "Алексей Гурьев <guriev@dk-lab.ru>" {
		t.Errorf("Expected decoded From 'Алексей Гурьев <guriev@dk-lab.ru>', got '%s'", result.From)
	}

	if len(result.To) != 1 || result.To[0] != "Тест <recipient@example.com>" {
		t.Errorf("Expected decoded To ['Тест <recipient@example.com>'], got %#v", result.To)
	}

	if result.Subject != "Encoded Subject" {
		t.Errorf("Expected Subject 'Encoded Subject', got '%s'", result.Subject)
	}
}

func TestParser_Parse_MultipartMessage(t *testing.T) {
	ctx := context.Background()
	parser := NewParser()

	// Prepare multipart message with text and HTML
	plainTextPart := &gmail.MessagePart{
		MimeType: "text/plain",
		Body: &gmail.MessagePartBody{
			Data: encodeBase64("Plain text version"),
		},
	}

	htmlPart := &gmail.MessagePart{
		MimeType: "text/html",
		Body: &gmail.MessagePartBody{
			Data: encodeBase64("<html><body>HTML version</body></html>"),
		},
	}

	msg := &gmail.Message{
		Id: "multipart-test",
		Payload: &gmail.MessagePart{
			Headers: []*gmail.MessagePartHeader{
				{Name: "From", Value: "test@example.com"},
				{Name: "Subject", Value: "Multipart Test"},
			},
			MimeType: "multipart/alternative",
			Parts:    []*gmail.MessagePart{plainTextPart, htmlPart},
		},
	}

	result, err := parser.Parse(ctx, msg)
	if err != nil {
		t.Fatalf("Parse() failed: %v", err)
	}

	if !strings.Contains(result.PlainText, "Plain text") {
		t.Errorf("Expected PlainText to contain 'Plain text', got '%s'", result.PlainText)
	}

	if !strings.Contains(result.HTML, "HTML version") {
		t.Errorf("Expected HTML to contain 'HTML version', got '%s'", result.HTML)
	}
}

func TestParser_Parse_WithAttachment(t *testing.T) {
	ctx := context.Background()
	parser := NewParser()

	// Prepare message with attachment
	attachmentPart := &gmail.MessagePart{
		MimeType: "application/pdf",
		Filename: "document.pdf",
		Headers:  []*gmail.MessagePartHeader{},
		Body:     &gmail.MessagePartBody{AttachmentId: "attachment-123"},
	}

	textPart := &gmail.MessagePart{
		MimeType: "text/plain",
		Body: &gmail.MessagePartBody{
			Data: encodeBase64("Message with attachment"),
		},
	}

	msg := &gmail.Message{
		Id: "attachment-test",
		Payload: &gmail.MessagePart{
			Headers: []*gmail.MessagePartHeader{
				{Name: "From", Value: "sender@test.com"},
				{Name: "Subject", Value: "Test with Attachment"},
			},
			MimeType: "multipart/mixed",
			Parts:    []*gmail.MessagePart{textPart, attachmentPart},
		},
	}

	result, err := parser.Parse(ctx, msg)
	if err != nil {
		t.Fatalf("Parse() failed: %v", err)
	}

	if len(result.Attachments) != 1 {
		t.Errorf("Expected 1 attachment, got %d", len(result.Attachments))
	}

	if len(result.Attachments) > 0 && result.Attachments[0].Filename != "document.pdf" {
		t.Errorf("Expected attachment filename 'document.pdf', got '%s'", result.Attachments[0].Filename)
	}
}

func TestParser_Parse_WithInlineImage(t *testing.T) {
	ctx := context.Background()
	parser := NewParser()

	// Prepare message with inline image
	inlineImagePart := &gmail.MessagePart{
		MimeType: "image/png",
		Headers: []*gmail.MessagePartHeader{
			{Name: "Content-ID", Value: "<image-123>"},
		},
		Body: &gmail.MessagePartBody{
			Data: encodeBase64("fake-image-data"),
		},
	}

	htmlPart := &gmail.MessagePart{
		MimeType: "text/html",
		Body: &gmail.MessagePartBody{
			Data: encodeBase64("<html><body><img src=\"cid:image-123\"/></body></html>"),
		},
	}

	msg := &gmail.Message{
		Id: "inline-image-test",
		Payload: &gmail.MessagePart{
			Headers: []*gmail.MessagePartHeader{
				{Name: "From", Value: "sender@test.com"},
				{Name: "Subject", Value: "Test with Inline Image"},
			},
			MimeType: "multipart/related",
			Parts:    []*gmail.MessagePart{htmlPart, inlineImagePart},
		},
	}

	result, err := parser.Parse(ctx, msg)
	if err != nil {
		t.Fatalf("Parse() failed: %v", err)
	}

	if len(result.InlineImages) != 1 {
		t.Errorf("Expected 1 inline image, got %d", len(result.InlineImages))
	}
}

func TestParser_Parse_NoPayload(t *testing.T) {
	ctx := context.Background()
	parser := NewParser()

	msg := &gmail.Message{
		Id: "empty-test",
		// No payload
	}

	result, err := parser.Parse(ctx, msg)
	if err != nil {
		t.Fatalf("Parse() failed: %v", err)
	}

	if result.MessageID != "empty-test" {
		t.Errorf("Expected MessageID 'empty-test', got '%s'", result.MessageID)
	}
}

func TestNormalizeCharset(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "windows-1251 to utf-8",
			input:    "charset=windows-1251",
			expected: "charset=utf-8",
		},
		{
			name:     "koi8-r to utf-8",
			input:    "charset=koi8-r",
			expected: "charset=utf-8",
		},
		{
			name:     "iso-8859-5 to utf-8",
			input:    "charset=iso-8859-5",
			expected: "charset=utf-8",
		},
		{
			name:     "already utf-8",
			input:    "charset=utf-8",
			expected: "charset=utf-8",
		},
		{
			name:     "html with old charset",
			input:    "<meta charset=windows-1251> Hello",
			expected: "<meta charset=utf-8> Hello",
		},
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

func TestStripHTMLTags(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "simple html",
			input:    "<p>Hello</p>",
			expected: "Hello",
		},
		{
			name:     "nested tags",
			input:    "<div><span>Nested</span></div>",
			expected: "Nested",
		},
		{
			name:     "text with multiple tags",
			input:    "<p>First</p> <p>Second</p>",
			expected: "First Second",
		},
		{
			name:     "no tags",
			input:    "Plain text",
			expected: "Plain text",
		},
		{
			name:     "empty string",
			input:    "",
			expected: "",
		},
		{
			name:     "only tags",
			input:    "<html><body></body></html>",
			expected: "",
		},
		{
			name:     "tags with attributes",
			input:    `<div class="container"><p id="text">Content</p></div>`,
			expected: "Content",
		},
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

func TestParser_Parse_ComplexMessage(t *testing.T) {
	ctx := context.Background()
	parser := NewParser()

	// Create a more complex multipart message structure
	// multipart/mixed (body + attachment)
	//   ├─ multipart/alternative (text + html)
	//   │  ├─ text/plain
	//   │  └─ text/html
	//   └─ application/pdf (attachment)

	plainTextPart := &gmail.MessagePart{
		MimeType: "text/plain",
		Body: &gmail.MessagePartBody{
			Data: encodeBase64("This is the plain text version"),
		},
	}

	htmlPart := &gmail.MessagePart{
		MimeType: "text/html",
		Body: &gmail.MessagePartBody{
			Data: encodeBase64("<html><body><p>This is the HTML version</p></body></html>"),
		},
	}

	alternativePart := &gmail.MessagePart{
		MimeType: "multipart/alternative",
		Parts:    []*gmail.MessagePart{plainTextPart, htmlPart},
	}

	attachmentPart := &gmail.MessagePart{
		MimeType: "application/pdf",
		Filename: "report.pdf",
		Body:     &gmail.MessagePartBody{AttachmentId: "pdf-123"},
	}

	msg := &gmail.Message{
		Id: "complex-test",
		Payload: &gmail.MessagePart{
			Headers: []*gmail.MessagePartHeader{
				{Name: "From", Value: "admin@example.com"},
				{Name: "To", Value: "user@example.com"},
				{Name: "Subject", Value: "Complex Message"},
				{Name: "Date", Value: "Tue, 02 Jan 2024 10:30:00 +0000"},
			},
			MimeType: "multipart/mixed",
			Parts:    []*gmail.MessagePart{alternativePart, attachmentPart},
		},
	}

	result, err := parser.Parse(ctx, msg)
	if err != nil {
		t.Fatalf("Parse() failed: %v", err)
	}

	// Verify all components are parsed
	if result.MessageID != "complex-test" {
		t.Errorf("MessageID mismatch")
	}
	if result.From != "admin@example.com" {
		t.Errorf("From mismatch")
	}
	if result.Subject != "Complex Message" {
		t.Errorf("Subject mismatch")
	}
	if !strings.Contains(result.PlainText, "plain text version") {
		t.Errorf("PlainText not extracted correctly")
	}
	if !strings.Contains(result.HTML, "HTML version") {
		t.Errorf("HTML not extracted correctly")
	}
	if len(result.Attachments) != 1 || result.Attachments[0].Filename != "report.pdf" {
		t.Errorf("Attachment not extracted correctly")
	}
}

// Helper function to encode strings to base64 the way Gmail API does
func encodeBase64(s string) string {
	return base64.URLEncoding.EncodeToString([]byte(s))
}

// BenchmarkParser_Parse benchmarks the Parse method
func BenchmarkParser_Parse(b *testing.B) {
	ctx := context.Background()

	msg := &gmail.Message{
		Id: "bench-test",
		Payload: &gmail.MessagePart{
			Headers: []*gmail.MessagePartHeader{
				{Name: "From", Value: "sender@example.com"},
				{Name: "Subject", Value: "Benchmark Test"},
			},
			MimeType: "text/plain",
			Body: &gmail.MessagePartBody{
				Data: encodeBase64("This is a benchmark test message"),
			},
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		parser := NewParser()
		_, _ = parser.Parse(ctx, msg)
	}
}

// BenchmarkStripHTMLTags benchmarks the StripHTMLTags function
func BenchmarkStripHTMLTags(b *testing.B) {
	htmlContent := `<html>
		<head><title>Test</title></head>
		<body>
			<div class="container">
				<h1>Welcome</h1>
				<p>This is a <strong>test</strong> message with <a href="#">links</a>.</p>
			</div>
		</body>
	</html>`

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = StripHTMLTags(htmlContent)
	}
}
