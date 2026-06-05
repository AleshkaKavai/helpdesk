package mail

import (
	"context"
	"encoding/base64"
	"fmt"
	"mime"
	"net/mail"
	"strings"

	"github.com/alexeidkl/helpdesk/internal/mail/payload"
	"google.golang.org/api/gmail/v1"
)

// Part представляет часть письма (HTML, plain text, attachment)
type Part struct {
	MimeType  string
	Data      []byte
	Filename  string
	ContentID string
	Encoding  string
}

// GmailMessage представляет парсированное письмо из Gmail
type GmailMessage struct {
	MessageID    string
	From         string
	To           []string
	Subject      string
	PlainText    string
	HTML         string
	Attachments  []Part
	InlineImages map[string][]byte // ContentID -> data
	Headers      []payload.HeaderInfo
	Date         string
}

// Parser парсит структуру Gmail сообщения
type Parser struct {
	inlineImages map[string][]byte
	plainText    string
	html         string
}

func decodeHeaderValue(value string) string {
	if value == "" {
		return ""
	}

	decoded, err := new(mime.WordDecoder).DecodeHeader(value)
	if err != nil {
		return strings.TrimSpace(value)
	}
	return strings.TrimSpace(decoded)
}

func formatAddress(addr *mail.Address) string {
	if addr == nil {
		return ""
	}

	if addr.Name == "" {
		return strings.TrimSpace(addr.Address)
	}

	return strings.TrimSpace(fmt.Sprintf("%s <%s>", addr.Name, addr.Address))
}

func parseAddressList(headerValue string) []string {
	cleanValue := decodeHeaderValue(headerValue)
	if cleanValue == "" {
		return nil
	}

	addresses, err := mail.ParseAddressList(cleanValue)
	if err != nil {
		return []string{strings.TrimSpace(cleanValue)}
	}

	result := make([]string, 0, len(addresses))
	for _, addr := range addresses {
		formatted := formatAddress(addr)
		if formatted != "" {
			result = append(result, formatted)
		}
	}
	return result
}

func parseAddress(headerValue string) string {
	addresses := parseAddressList(headerValue)
	fmt.Println("Parsed addresses:", addresses)
	if len(addresses) == 0 {
		return ""
	}
	return addresses[0]
}

// NewParser создаёт новый парсер
func NewParser() *Parser {
	return &Parser{
		inlineImages: make(map[string][]byte),
		plainText:    "",
		html:         "",
	}
}

// Parse парсит Gmail Message в структурированный формат
func (p *Parser) Parse(ctx context.Context, msg *gmail.Message) (*GmailMessage, error) {
	if msg == nil {
		return nil, fmt.Errorf("message is nil")
	}

	// reset for this message
	p.plainText = ""
	p.html = ""
	p.inlineImages = make(map[string][]byte)

	result := &GmailMessage{
		MessageID:    msg.Id,
		Attachments:  []Part{},
		InlineImages: make(map[string][]byte),
		To:           []string{},
		Headers:      []payload.HeaderInfo{},
	}

	// If no payload, return empty result
	if msg.Payload == nil {
		return result, nil
	}

	// Parse headers
	for _, header := range msg.Payload.Headers {
		if header == nil {
			continue
		}
		result.Headers = append(result.Headers, payload.HeaderInfo{Key: header.Name, Value: header.Value})
		switch header.Name {
		case "From":
			result.From = parseAddress(header.Value)
		case "To":
			result.To = append(result.To, parseAddressList(header.Value)...)
		case "Subject":
			result.Subject = decodeHeaderValue(header.Value)
		case "Date":
			result.Date = header.Value
		}
	}

	// Parse body and parts
	result.Attachments = p.parseParts(msg.Payload.Parts)
	result.InlineImages = p.inlineImages
	result.PlainText = p.plainText
	result.HTML = p.html

	// If no parts, try direct body
	if len(msg.Payload.Parts) == 0 && msg.Payload.Body != nil {
		data, mimeType := p.decodeBodyData(msg.Payload.Body.Data, msg.Payload.MimeType)
		switch mimeType {
		case "text/plain":
			result.PlainText = string(data)
		case "text/html":
			result.HTML = string(data)
		}
	}

	return result, nil
}

// parseParts рекурсивно парсит части письма
func (p *Parser) parseParts(parts []*gmail.MessagePart) []Part {
	attachments := []Part{}

	for _, part := range parts {
		// Check if this is an attachment
		if part.Filename != "" && part.Body != nil && part.Body.AttachmentId != "" {
			// Attachment
			attachments = append(attachments, Part{
				Filename:  part.Filename,
				MimeType:  part.MimeType,
				ContentID: p.getHeaderValue(part.Headers, "Content-ID"),
			})
		} else if part.Body != nil && (part.Body.Data != "" || part.Body.Size > 0) {
			// Content part (text/plain, text/html, or inline image)
			data, mimeType := p.decodeBodyData(part.Body.Data, part.MimeType)

			contentID := p.getHeaderValue(part.Headers, "Content-ID")
			if contentID != "" {
				// Inline image
				contentID = strings.Trim(contentID, "<>")
				p.inlineImages[contentID] = data
			} else if mimeType == "text/plain" {
				// Plain text content
				p.plainText += string(data)
			} else if mimeType == "text/html" {
				// HTML content
				p.html += string(data)
			}
		}

		// Recursively parse nested parts
		if len(part.Parts) > 0 {
			nested := p.parseParts(part.Parts)
			attachments = append(attachments, nested...)
		}
	}

	return attachments
}

// decodeBodyData декодирует base64-encoded body
func (p *Parser) decodeBodyData(data, mimeType string) ([]byte, string) {
	if data == "" {
		return []byte{}, mimeType
	}

	decoded, err := base64.URLEncoding.DecodeString(data)
	if err != nil {
		// fallback: return as-is
		return []byte(data), mimeType
	}

	return decoded, mimeType
}

// getHeaderValue получает значение header из списка
func (p *Parser) getHeaderValue(headers []*gmail.MessagePartHeader, name string) string {
	for _, h := range headers {
		if h.Name == name {
			return h.Value
		}
	}
	return ""
}

// NormalizeCharset заменяет старые charset на utf-8
func NormalizeCharset(html string) string {
	html = strings.ReplaceAll(html, "charset=windows-1251", "charset=utf-8")
	html = strings.ReplaceAll(html, "charset=koi8-r", "charset=utf-8")
	html = strings.ReplaceAll(html, "charset=iso-8859-5", "charset=utf-8")
	return html
}

// StripHTMLTags удаляет HTML теги из строки
func StripHTMLTags(s string) string {
	var builder strings.Builder
	inTag := false
	for _, r := range s {
		if r == '<' {
			inTag = true
		} else if r == '>' {
			inTag = false
		} else if !inTag {
			builder.WriteRune(r)
		}
	}
	return builder.String()
}
