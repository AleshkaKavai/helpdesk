package payload

import (
	"context"
	"encoding/base64"
	"strings"

	"github.com/alexeidkl/helpdesk/internal/base"
	gmail "google.golang.org/api/gmail/v1"
)

// AttachmentInfo represents attachment metadata and content
type AttachmentInfo struct {
	Name      string
	Base64    string
	ContentId []string
}

// HeaderInfo represents email header key-value pair
type HeaderInfo struct {
	Key   string
	Value string
}

// ExtractAttachments traverses message parts and extracts attachment data
func ExtractAttachments(
	parts []*gmail.MessagePart,
	messageID string,
	fetchAttachmentFn func(ctx context.Context, msgID, attID string) ([]byte, error),
	warnFn func(msg string, args ...interface{}),
) ([]AttachmentInfo, error) {
	attachments := []AttachmentInfo{}
	walkParts(parts, messageID, fetchAttachmentFn, warnFn, func(info AttachmentInfo) {
		attachments = append(attachments, info)
	})
	return attachments, nil
}

// walkParts recursively traverses Gmail message parts
func walkParts(
	parts []*gmail.MessagePart,
	messageID string,
	fetchAttachmentFn func(ctx context.Context, msgID, attID string) ([]byte, error),
	warnFn func(msg string, args ...interface{}),
	onAttachmentFn func(AttachmentInfo),
) {
	if parts == nil {
		return
	}

	for _, p := range parts {
		if p == nil {
			continue
		}

		// Check if this is an attachment
		if p.Filename != "" && p.Body != nil && p.Body.AttachmentId != "" {
			// Use background context since we're in callback
			raw, err := fetchAttachmentFn(context.Background(), messageID, p.Body.AttachmentId)
			if err != nil {
				warnFn("failed to fetch attachment: %s: %v", p.Filename, err)
				continue
			}

			var contentIds []string

			hi := ExtractHeaders(p)

			if hi != nil {
				contentIds = append(contentIds, FindHeaderValues(hi, "X-Attachment-Id")...)
			}

			b64 := decodeAndEncodeBase64(raw)
			onAttachmentFn(AttachmentInfo{
				Name:      p.Filename,
				Base64:    b64,
				ContentId: contentIds,
			})
		}

		// Recursively process nested parts
		if len(p.Parts) > 0 {
			walkParts(p.Parts, messageID, fetchAttachmentFn, warnFn, onAttachmentFn)
		}
	}
}

// decodeAndEncodeBase64 handles various base64 encodings from Gmail API
func decodeAndEncodeBase64(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}

	s := string(raw)

	// Try URL encoding first
	if decoded, err := base64.URLEncoding.DecodeString(s); err == nil {
		return base64.StdEncoding.EncodeToString(decoded)
	}

	// Try standard encoding
	if decoded, err := base64.StdEncoding.DecodeString(s); err == nil {
		return base64.StdEncoding.EncodeToString(decoded)
	}

	// Fallback: treat as raw bytes
	return base64.StdEncoding.EncodeToString(raw)
}

// ExtractHeaders collects all headers from Gmail MessagePart payload
func ExtractHeaders(payload *gmail.MessagePart) []HeaderInfo {
	headers := []HeaderInfo{}
	if payload == nil || payload.Headers == nil {
		return headers
	}

	for _, h := range payload.Headers {
		if h != nil && h.Name != "" {
			headers = append(headers, HeaderInfo{
				Key:   h.Name,
				Value: base.ExtractFromBrackets(h.Value),
			})
		}
	}
	return headers
}

// FindHeaderValue finds specific header value (case-insensitive)
func FindHeaderValue(headers []HeaderInfo, key string) string {
	keyLower := strings.ToLower(key)
	for _, h := range headers {
		if strings.ToLower(h.Key) == keyLower {
			return h.Value
		}
	}
	return ""
}

func FindHeaderValues(headers []HeaderInfo, key string) []string {
	var results []string
	keyLower := strings.ToLower(key)
	for _, h := range headers {
		if strings.ToLower(h.Key) == keyLower {
			results = append(results, h.Value)
		}
	}
	return results
}

// BuildPayload constructs the JSON structure for forwarding
func BuildPayload(subject, bodyText string, headers []HeaderInfo, attachments []AttachmentInfo, body_html string) map[string]interface{} {
	// Convert headers to map format
	headerMaps := make([]map[string]string, 0, len(headers))
	for _, h := range headers {
		headerMaps = append(headerMaps, map[string]string{
			"key":   h.Key,
			"value": h.Value,
		})
	}

	// Convert attachments to map format
	attachmentMaps := make([]map[string]string, 0, len(attachments))
	for _, a := range attachments {
		attMap := map[string]string{
			"name":   a.Name,
			"base64": a.Base64,
		}
		// Add content_id if available (used for inline images)
		if len(a.ContentId) != 0 {
			attMap["content_id"] = strings.Join(a.ContentId, ",")
		}
		attachmentMaps = append(attachmentMaps, attMap)
	}

	return map[string]interface{}{
		"action": "add",
		"data": map[string]interface{}{
			"subject":     subject,
			"body":        bodyText,
			"headers":     headerMaps,
			"attachments": attachmentMaps,
			"body_html":   body_html,
		},
	}
}
