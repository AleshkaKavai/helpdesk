package mail

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"google.golang.org/api/gmail/v1"

	"github.com/alexeidkl/helpdesk/internal/config"
	"github.com/alexeidkl/helpdesk/internal/forwarder"
	"github.com/alexeidkl/helpdesk/internal/logger"
	"github.com/alexeidkl/helpdesk/internal/mail/payload"
)

const (
	DefaultPollInterval    = 30 * time.Second
	DefaultMaxMailsProcess = 20
	DefaultMaxMailAgeHours = 1
)

// Processor handles mail processing logic
type Processor struct {
	mailClient MailClient
	forwarder  *forwarder.Client
	logger     *logger.CloseableLogger
	config     *config.Config
}

// NewProcessor creates a new mail processor
func NewProcessor(
	mailClient MailClient,
	forwarder *forwarder.Client,
	logger *logger.CloseableLogger,
	cfg *config.Config,
) *Processor {
	return &Processor{
		mailClient: mailClient,
		forwarder:  forwarder,
		logger:     logger,
		config:     cfg,
	}
}

// ProcessMailLoop runs the main mail processing loop
func (p *Processor) ProcessMailLoop(ctx context.Context) error {
	p.logger.Info("Mail processor starting")

	maxMails := p.config.Helpdesk.MaxMailsToProcess
	if maxMails == 0 {
		maxMails = DefaultMaxMailsProcess
	}
	maxHours := p.config.Helpdesk.MaxMailAgeHours
	if maxHours == 0 {
		maxHours = DefaultMaxMailAgeHours
	}

	poolInterval := p.config.RunConfig.Timeout
	if poolInterval <= 0 {
		poolInterval = DefaultPollInterval
	}

	ticker := time.NewTicker(poolInterval)
	defer ticker.Stop()

	for i := 0; i < p.config.RunConfig.CountRun; i++ {
		select {
		case <-ctx.Done():
			p.logger.Info("Mail processor stopping")
			return nil
		case <-ticker.C:
			p.processPendingMails(ctx, int(maxHours), int(maxMails))
		}
	}
	return nil
}

// processPendingMails fetches and processes unread messages
func (p *Processor) processPendingMails(ctx context.Context, maxHours int, maxMails int) {
	msgs, err := p.mailClient.FetchRecentUnreadMessages(ctx, maxHours, int64(maxMails))
	if err != nil {
		p.logger.Warn("Failed to fetch messages", "error", err)
		return
	}

	if len(msgs) == 0 {
		return
	}

	p.logger.Info("Processing messages", "count", len(msgs))

	for _, m := range msgs {
		if ctx.Err() != nil {
			break
		}

		if m == nil || m.MessageID == "" {
			continue
		}

		// Process and forward
		if err := p.processAndForwardMessage(ctx, m.MessageID); err != nil {
			p.logger.Warn("Failed to forward message", "message_id", m.MessageID, "error", err)
			continue
		}

		// Mark as read
		if err := p.mailClient.MarkAsRead(ctx, m.MessageID); err != nil {
			p.logger.Warn("Failed to mark as read", "message_id", m.MessageID, "error", err)
		}
	}
}

// processAndForwardMessage processes a single message and forwards it
func (p *Processor) processAndForwardMessage(ctx context.Context, messageID string) error {
	// Fetch full message with attachments
	full, err := p.mailClient.FetchMessageWithAttachments(ctx, messageID)
	if err != nil {
		return fmt.Errorf("fetch message: %w", err)
	}

	if full == nil {
		return fmt.Errorf("empty message")
	}

	// Build payload from message
	payloadData, err := p.buildMessagePayload(ctx, full)
	if err != nil {
		p.logger.Warn("Failed to build payload", "message_id", messageID, "error", err)
		return err
	}

	// Send to endpoint
	if err := p.forwarder.Forward(ctx, payloadData); err != nil {
		return fmt.Errorf("forward payload: %w", err)
	}

	p.logger.Info("Forwarded message", "message_id", messageID)
	return nil
}

// buildMessagePayload builds a forwarding payload from a Gmail message
func (p *Processor) buildMessagePayload(ctx context.Context, full interface{}) (forwarder.PayloadData, error) {
	// Ensure we have the expected *gmail.Message type
	gmailMsg, ok := full.(*gmail.Message)
	if !ok {
		p.logger.Warn("unexpected message type", "type", fmt.Sprintf("%T", full))
		return forwarder.PayloadData{}, fmt.Errorf("invalid message type: %T", full)
	}

	// Parse message to get body text
	parsed, err := p.mailClient.ParseMessage(ctx, gmailMsg)
	if err != nil {
		p.logger.Warn("parse message failed", "error", err)
	}

	bodyText := ""
	if parsed != nil {
		bodyText = parsed.PlainText
	}

	// Extract headers
	headers := payload.ExtractHeaders(gmailMsg.Payload)

	// Extract attachments
	parts := []*gmail.MessagePart(nil)
	if gmailMsg.Payload != nil {
		parts = gmailMsg.Payload.Parts
	}
	attachments, err := payload.ExtractAttachments(parts, "", p.mailClient.FetchAttachment, p.logger.Warn)
	if err != nil {
		p.logger.Warn("extract attachments failed", "error", err)
		attachments = []payload.AttachmentInfo{}
	}

	// Build payload map
	payloadMap := payload.BuildPayload(bodyText, headers, attachments)

	// Convert to PayloadData
	return p.convertMapToPayloadData(payloadMap)
}

// convertMapToPayloadData converts map to PayloadData struct
func (p *Processor) convertMapToPayloadData(m map[string]interface{}) (forwarder.PayloadData, error) {
	data := forwarder.PayloadData{}

	if action, ok := m["action"].(string); ok {
		data.Action = action
	}

	if dataMap, ok := m["data"].(map[string]interface{}); ok {
		if body, ok := dataMap["body"].(string); ok {
			data.Data.Body = body
		}

		if headers, ok := dataMap["headers"].([]interface{}); ok {
			data.Data.Headers = make([]map[string]string, 0, len(headers))
			for _, h := range headers {
				if headerMap, ok := h.(map[string]interface{}); ok {
					header := make(map[string]string)
					if key, ok := headerMap["key"].(string); ok {
						header["key"] = key
					}
					if value, ok := headerMap["value"].(string); ok {
						header["value"] = value
					}
					data.Data.Headers = append(data.Data.Headers, header)
				}
			}
		}

		if attachments, ok := dataMap["attachments"].([]interface{}); ok {
			data.Data.Attachments = make([]map[string]string, 0, len(attachments))
			for _, a := range attachments {
				if attMap, ok := a.(map[string]interface{}); ok {
					att := make(map[string]string)
					if name, ok := attMap["name"].(string); ok {
						att["name"] = name
					}
					if base64, ok := attMap["base64"].(string); ok {
						att["base64"] = base64
					}
					data.Data.Attachments = append(data.Data.Attachments, att)
				}
			}
		}
	}

	return data, nil
}

// DebugPayload logs payload for debugging
func (p *Processor) DebugPayload(payload interface{}) {
	b, err := json.Marshal(payload)
	if err == nil {
		p.logger.Debug("message payload built", "payload_size", len(b))
	}
}
