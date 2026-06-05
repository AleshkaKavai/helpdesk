package mail

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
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
	messages   map[string]*MessageRecord
}

type MessageRecord struct {
	message *GmailMessage
	sending bool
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
		messages:   make(map[string]*MessageRecord),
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

	pollInterval := p.config.RunConfig.Timeout
	if pollInterval <= 0 {
		pollInterval = DefaultPollInterval
	}

	p.logger.Info("Mail processor configured", "poll_interval", pollInterval.String(), "max_mails", maxMails, "max_mail_age_hours", maxHours, "count_run", p.config.RunConfig.CountRun)

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for i := 0; p.config.RunConfig.CountRun == 0 || i < p.config.RunConfig.CountRun; i++ {
		select {
		case <-ctx.Done():
			p.logger.Info("Mail processor stopping")
			return nil
		case <-ticker.C:
			err := p.processPendingMails(ctx, maxHours, maxMails)
			if err != nil {
				p.logger.Warn("Failed to process pending mails", "error", err)
				continue
			}
			p.logger.Debug("Mail processor tick completed", "iteration", i+1, "count_run", p.config.RunConfig.CountRun)
		}
	}
	return nil
}

// processPendingMails fetches and processes unread messages
func (p *Processor) processPendingMails(ctx context.Context, maxHours int, maxMails int) error {
	msgs, err := p.mailClient.FetchRecentUnreadMessages(ctx, maxHours, int64(maxMails))
	if err != nil {
		p.logger.Warn("Failed to fetch messages", "error", err)
		return err
	}
	p.logger.Debug("Fetched unread messages", "count", len(msgs), "max_hours", maxHours, "max_mails", maxMails)

	for _, m := range msgs {
		if m == nil || m.MessageID == "" {
			continue
		}

		if _, ok := p.messages[m.MessageID]; ok {
			continue
		}
		// Create new struct instance for each message to avoid pointer-to-loop-variable bug
		p.messages[m.MessageID] = &MessageRecord{
			message: m,
			sending: false,
		}
	}

	p.logger.Debug("Queued new unread messages for processing", "queued_total", len(p.messages))

	if len(p.messages) == 0 {
		return nil
	}

	p.logger.Debug("Processing messages", "count", len(p.messages))

	for _, m := range p.messages {
		if ctx.Err() != nil {
			break
		}

		if m.message == nil || m.message.MessageID == "" {
			continue
		}

		if !m.sending {
			// Process and forward
			if err := p.processAndForwardMessage(ctx, m.message.MessageID); err != nil {
				// If message was removed/moved on the server, treat as non-fatal and remove from queue
				if strings.Contains(err.Error(), "message not found") {
					p.logger.Debug("Message not found on server, removing from queue", "message_id", m.message.MessageID)
					_ = p.DeleteMessage(m.message.MessageID)
					continue
				}
				p.logger.Warn("Failed to forward message", "message_id", m.message.MessageID, "error", err)
				continue
			}
			m.sending = true
		}
		continue
		// Mark as read
		if err := p.mailClient.MarkAsRead(ctx, m.message.MessageID); err != nil {
			p.logger.Warn("Failed to mark as read", "message_id", m.message.MessageID, "error", err)
			continue
		}
		// Clear message from processor
		if err := p.DeleteMessage(m.message.MessageID); err != nil {
			p.logger.Warn("Failed to clear message", "message_id", m.message.MessageID, "error", err)
		}
	}
	return nil
}

func (p *Processor) DeleteMessage(id string) error {
	delete(p.messages, id)
	return nil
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

	// Build payload from message (handles both *gmail.Message and *GmailMessage)
	payloadData, err := p.buildMessagePayload(ctx, full)
	if err != nil {
		p.logger.Warn("Failed to build payload", "message_id", messageID, "error", err)
		return err
	}

	// Send to endpoint
	if err := p.forwarder.Forward(ctx, p.config, p.logger, payloadData); err != nil {
		return fmt.Errorf("forward payload: %w", err)
	}

	p.logger.Info("Forwarded message", "message_id", messageID)
	return nil
}

// buildMessagePayload builds a forwarding payload from a mail message
// Accepts either *gmail.Message (Gmail API) or *GmailMessage (IMAP, already parsed)
func (p *Processor) buildMessagePayload(ctx context.Context, rawMsg interface{}) (forwarder.PayloadData, error) {
	var parsed *GmailMessage
	var err error

	fmt.Println(rawMsg)

	// Handle both Gmail API and IMAP message types
	if gmailMsg, ok := rawMsg.(*gmail.Message); ok {
		// Gmail API message - needs parsing
		parsed, err = p.mailClient.ParseMessage(ctx, gmailMsg)
		if err != nil {
			p.logger.Warn("parse Gmail message failed", "error", err)
		}
	} else if gmailMsg, ok := rawMsg.(*GmailMessage); ok {
		// IMAP message - already parsed
		parsed = gmailMsg
	} else {
		return forwarder.PayloadData{}, fmt.Errorf("unsupported message type: %T", rawMsg)
	}

	subject := parsed.Subject
	bodyText := ""
	bodyHTML := ""
	if parsed != nil {
		bodyText = parsed.PlainText
		bodyHTML = parsed.HTML
	}

	// Extract headers and attachments based on message type
	var headers []payload.HeaderInfo
	var attachments []payload.AttachmentInfo

	if gmailAPIMsg, ok := rawMsg.(*gmail.Message); ok {
		// Gmail API message - extract from raw message
		headers = payload.ExtractHeaders(gmailAPIMsg.Payload)
		p.logger.Debug("buildMessagePayload: Headers extracted", "count", len(headers))
		for i, h := range headers {
			p.logger.Debug("buildMessagePayload: Header detail", "index", i, "key", h.Key, "value_length", len(h.Value))
		}

		// Extract attachments
		parts := []*gmail.MessagePart(nil)
		if gmailAPIMsg.Payload != nil {
			parts = gmailAPIMsg.Payload.Parts
			p.logger.Debug("buildMessagePayload: Message has payload parts", "parts_count", len(parts))
		} else {
			p.logger.Debug("buildMessagePayload: Message payload is nil")
		}
		var err error
		attachments, err = payload.ExtractAttachments(parts, gmailAPIMsg.Id, p.mailClient.FetchAttachment, p.logger.Warn)
		if err != nil {
			p.logger.Warn("extract attachments failed", "error", err)
			attachments = []payload.AttachmentInfo{}
		}
	} else if imapMsg, ok := rawMsg.(*GmailMessage); ok {
		// IMAP message - already parsed, use parsed headers and attachments
		headers = imapMsg.Headers
		if imapMsg.Attachments != nil {
			for _, att := range imapMsg.Attachments {
				attachments = append(attachments, payload.AttachmentInfo{
					Name:      att.Filename,
					Base64:    string(att.Data),
					ContentId: []string{att.ContentID},
				})
			}
		}
		p.logger.Debug("buildMessagePayload: IMAP message attachments", "count", len(attachments))
	}

	// Build payload map
	payloadMap := payload.BuildPayload(subject, bodyText, headers, attachments, bodyHTML)
	p.logger.Debug("buildMessagePayload: Payload map created",
		"headers_count", len(headers),
		"attachments_count", len(attachments))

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

		if bodyHTML, ok := dataMap["body_html"].(string); ok {
			data.Data.BodyHTML = bodyHTML
		}

		if subject, ok := dataMap["subject"].(string); ok {
			data.Data.Subject = subject
		}

		// Process headers - convert from []interface{} to []map[string]string
		// Always initialize as empty slice to avoid null in JSON
		data.Data.Headers = make([]map[string]string, 0)
		if headers, ok := dataMap["headers"].([]map[string]string); ok {
			data.Data.Headers = headers
		} else {
			// на случай, если массив отсутствует или тип не тот — оставляем пустой слайс
			data.Data.Headers = make([]map[string]string, 0)
		}

		// Process attachments - convert from []interface{} to []map[string]string
		// Always initialize as empty slice to avoid null in JSON
		data.Data.Attachments = make([]map[string]string, 0)
		if attachments, ok := dataMap["attachments"].([]map[string]string); ok {
			data.Data.Attachments = attachments
		} else {
			data.Data.Attachments = make([]map[string]string, 0)
		}
	} else {
		p.logger.Error("convertMapToPayloadData: data field not found or wrong type", "type", fmt.Sprintf("%T", m["data"]))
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
