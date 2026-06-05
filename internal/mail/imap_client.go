package mail

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/mail"
	"strings"
	"time"

	"github.com/alexeidkl/helpdesk/internal/logger"
	"github.com/alexeidkl/helpdesk/internal/mail/parse"
	"github.com/alexeidkl/helpdesk/internal/mail/payload"
	"github.com/emersion/go-imap"
	"github.com/emersion/go-imap/client"
)

var ErrMissingFrom = errors.New("line from not found")

// IMAPClientConfig holds IMAP connection settings
type IMAPClientConfig struct {
	Server   string
	Username string
	Password string
	UseTLS   bool
	Insecure bool
	Folder   string
}

// IMAPClient implements IMAP email client
type IMAPClient struct {
	config *IMAPClientConfig
	log    *logger.CloseableLogger
}

// NewIMAPClient creates IMAP client
func NewIMAPClient(config *IMAPClientConfig, log *logger.CloseableLogger) *IMAPClient {
	if config.Folder == "" {
		config.Folder = "INBOX"
	}
	return &IMAPClient{config: config, log: log}
}

// FetchRecentUnreadMessages fetches unread messages
func (ic *IMAPClient) FetchRecentUnreadMessages(ctx context.Context, maxHours int, maxCount int64) ([]*GmailMessage, error) {
	c, err := ic.dial()
	if err != nil {
		return nil, fmt.Errorf("dial: %w", err)
	}
	defer c.Logout()

	mbox, err := c.Select(ic.config.Folder, false)
	if err != nil {
		return nil, fmt.Errorf("select: %w", err)
	}

	if mbox.Messages == 0 {
		return nil, nil
	}

	criteria := imap.NewSearchCriteria()
	criteria.WithoutFlags = []string{imap.SeenFlag}
	criteria.Since = time.Now().Add(-time.Duration(maxHours) * time.Hour)

	uids, err := c.Search(criteria)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}

	if len(uids) == 0 {
		return nil, nil
	}

	if int64(len(uids)) > maxCount {
		start := len(uids) - int(maxCount)
		uids = uids[start:]
	}

	seqSet := new(imap.SeqSet)
	seqSet.AddNum(uids...)

	messages := make(chan *imap.Message, 10)
	fetchItems := []imap.FetchItem{imap.FetchEnvelope, imap.FetchUid, imap.FetchRFC822}
	err = c.UidFetch(seqSet, fetchItems, messages)
	if err != nil {
		return nil, fmt.Errorf("fetch: %w", err)
	}

	var result []*GmailMessage
	for msg := range messages {
		if msg == nil {
			continue
		}
		if gmailMsg := ic.parseMessage(msg); gmailMsg != nil {
			result = append(result, gmailMsg)
		}
	}

	return result, nil
}

// parseMessage parses IMAP message
func (ic *IMAPClient) parseMessage(msg *imap.Message) *GmailMessage {
	if msg == nil {
		return nil
	}
	gmailMsg := &GmailMessage{
		MessageID: fmt.Sprintf("%d", msg.Uid),
		Headers:   []payload.HeaderInfo{},
	}

	if msg.Envelope != nil {
		gmailMsg.Subject = msg.Envelope.Subject
		gmailMsg.Date = msg.Envelope.Date.Format("2006-01-02 15:04:05")
		if len(msg.Envelope.From) > 0 {
			gmailMsg.From = msg.Envelope.From[0].Address()
		} else {
			ic.log.Warn("missing From address in envelope")
		}
		for _, to := range msg.Envelope.To {
			gmailMsg.To = append(gmailMsg.To, to.Address())
		}
	}

	bodySection := msg.GetBody(&imap.BodySectionName{})
	if bodySection == nil {
		return gmailMsg
	}

	emailMsg, err := mail.ReadMessage(bodySection)
	if err != nil {
		return gmailMsg
	}

	localBody := new(strings.Builder)
	if _, err := io.Copy(localBody, emailMsg.Body); err != nil {
		ic.log.Warn("Failed to read email body", "error", err)
	}

	parsedBody, err := parseBody(localBody.String())
	if err != nil {
		ic.log.Warn("Failed to parse email body", "error", err)
	} else {
		gmailMsg.PlainText = parsedBody.TextBody
		gmailMsg.HTML = parsedBody.HTMLBody
		for _, att := range parsedBody.Attachments {
			gmailMsg.Attachments = append(gmailMsg.Attachments, Part{
				Filename:  att.Filename,
				ContentID: att.ContentID,
				Data:      att.Data,
			})
		}
	}

	// Fallback values from raw headers when envelope data is missing or incomplete.
	if gmailMsg.From == "" {
		gmailMsg.From = parseAddress(emailMsg.Header.Get("From"))
		if gmailMsg.From == "" {
			gmailMsg.From = decodeHeaderValue(emailMsg.Header.Get("From"))
		}
	}
	if gmailMsg.Subject == "" {
		gmailMsg.Subject = decodeHeaderValue(emailMsg.Header.Get("Subject"))
	}
	if gmailMsg.Date == "" {
		gmailMsg.Date = emailMsg.Header.Get("Date")
	}
	if len(gmailMsg.To) == 0 {
		gmailMsg.To = parseAddressList(emailMsg.Header.Get("To"))
	}
	if len(gmailMsg.To) == 0 {
		gmailMsg.To = parseAddressList(emailMsg.Header.Get("Cc"))
	}

	for key, values := range emailMsg.Header {
		for _, value := range values {
			// Decode RFC2047 encoded header values for cleanliness (e.g. "=?UTF-8?B?...?=")
			decoded := decodeHeaderValue(value)
			gmailMsg.Headers = append(gmailMsg.Headers, payload.HeaderInfo{Key: key, Value: decoded})
		}
	}

	return gmailMsg
}

func parseBody(rawBody string) (*parse.ParsedEmail, error) {
	parseBody, err := parse.ParseEmail(rawBody)
	if err != nil {
		return nil, fmt.Errorf("failed to parse email body: %w", err)
	}
	return parseBody, nil
}

// MarkAsRead marks message as read
func (ic *IMAPClient) MarkAsRead(ctx context.Context, messageID string) error {
	c, err := ic.dial()
	if err != nil {
		return fmt.Errorf("dial: %w", err)
	}
	defer c.Logout()

	_, err = c.Select(ic.config.Folder, false)
	if err != nil {
		return err
	}

	var uid uint32
	if _, err := fmt.Sscanf(messageID, "%d", &uid); err != nil {
		return fmt.Errorf("invalid message id %q: %w", messageID, err)
	}

	seqSet := new(imap.SeqSet)
	seqSet.AddNum(uid)

	item := imap.FormatFlagsOp(imap.AddFlags, false)
	return c.Store(seqSet, item, []string{imap.SeenFlag}, nil)
}

// dial creates connection
func (ic *IMAPClient) dial() (*client.Client, error) {
	var c *client.Client
	var err error

	if ic.config.UseTLS {
		tlsConfig := &tls.Config{InsecureSkipVerify: ic.config.Insecure}
		c, err = client.DialTLS(ic.config.Server, tlsConfig)
	} else {
		c, err = client.Dial(ic.config.Server)
	}

	if err != nil {
		return nil, fmt.Errorf("dial %q (tls=%t): %w", ic.config.Server, ic.config.UseTLS, err)
	}

	if err := c.Login(ic.config.Username, ic.config.Password); err != nil {
		c.Logout()
		return nil, fmt.Errorf("login: %w", err)
	}

	return c, nil
}

// FetchMessageWithAttachments fetches a single message with all attachments
func (ic *IMAPClient) FetchMessageWithAttachments(ctx context.Context, messageID string) (interface{}, error) {
	// For IMAP, we return the GmailMessage directly
	c, err := ic.dial()
	if err != nil {
		return nil, fmt.Errorf("dial: %w", err)
	}
	defer c.Logout()

	_, err = c.Select(ic.config.Folder, false)
	if err != nil {
		return nil, fmt.Errorf("select: %w", err)
	}

	var uid uint32
	if _, err := fmt.Sscanf(messageID, "%d", &uid); err != nil {
		return nil, fmt.Errorf("invalid message id %q: %w", messageID, err)
	}

	seqSet := new(imap.SeqSet)
	seqSet.AddNum(uid)

	messages := make(chan *imap.Message, 1)
	fetchItems := []imap.FetchItem{imap.FetchEnvelope, imap.FetchUid, imap.FetchRFC822}
	// Use UidFetch because we pass UIDs (parsed from stored MessageID).
	err = c.UidFetch(seqSet, fetchItems, messages)
	if err != nil {
		return nil, fmt.Errorf("fetch: %w", err)
	}

	msg := <-messages
	if msg == nil {
		return nil, fmt.Errorf("message not found")
	}

	return ic.parseMessage(msg), nil
}

// ParseMessage parses a raw message into structured format
func (ic *IMAPClient) ParseMessage(ctx context.Context, rawMessage interface{}) (*GmailMessage, error) {
	if gmailMsg, ok := rawMessage.(*GmailMessage); ok {
		return gmailMsg, nil
	}
	return nil, fmt.Errorf("invalid message type: %T", rawMessage)
}

// FetchAttachment fetches attachment data
func (ic *IMAPClient) FetchAttachment(ctx context.Context, messageID, attachmentID string) ([]byte, error) {
	// IMAP attachment fetching would require more complex implementation
	// For now, return not implemented error
	return nil, fmt.Errorf("IMAP attachment fetching not yet implemented")
}
