package mail

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/mail"
	"time"

	"github.com/emersion/go-imap"
	"github.com/emersion/go-imap/client"
)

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
}

// NewIMAPClient creates IMAP client
func NewIMAPClient(config *IMAPClientConfig) *IMAPClient {
	if config.Folder == "" {
		config.Folder = "INBOX"
	}
	return &IMAPClient{config: config}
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
	err = c.Fetch(seqSet, nil, messages)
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
	}

	if msg.Envelope != nil {
		gmailMsg.Subject = msg.Envelope.Subject
		gmailMsg.Date = msg.Envelope.Date.Format("2006-01-02 15:04:05")
		if len(msg.Envelope.From) > 0 {
			gmailMsg.From = msg.Envelope.From[0].Address()
		}
		for _, to := range msg.Envelope.To {
			gmailMsg.To = append(gmailMsg.To, to.Address())
		}
	}

	bodySection := msg.GetBody(nil)
	if bodySection == nil {
		return gmailMsg
	}

	emailMsg, err := mail.ReadMessage(bodySection)
	if err != nil {
		return gmailMsg
	}

	data, _ := io.ReadAll(emailMsg.Body)
	gmailMsg.PlainText = string(data)

	return gmailMsg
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
	fmt.Sscanf(messageID, "%d", &uid)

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
		return nil, fmt.Errorf("dial: %w", err)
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
	fmt.Sscanf(messageID, "%d", &uid)

	seqSet := new(imap.SeqSet)
	seqSet.AddNum(uid)

	messages := make(chan *imap.Message, 1)
	err = c.Fetch(seqSet, nil, messages)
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
