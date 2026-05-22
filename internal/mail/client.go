package mail

import (
	"context"
)

// MailClient defines the interface for mail clients
// Both GmailClient and IMAPClient should implement this interface
type MailClient interface {
	// FetchRecentUnreadMessages fetches recent unread messages
	FetchRecentUnreadMessages(ctx context.Context, maxHours int, maxCount int64) ([]*GmailMessage, error)

	// FetchMessageWithAttachments fetches a single message with all attachments
	FetchMessageWithAttachments(ctx context.Context, messageID string) (interface{}, error)

	// MarkAsRead marks a message as read
	MarkAsRead(ctx context.Context, messageID string) error

	// ParseMessage parses a raw message into structured format
	ParseMessage(ctx context.Context, rawMessage interface{}) (*GmailMessage, error)

	// FetchAttachment fetches attachment data
	FetchAttachment(ctx context.Context, messageID, attachmentID string) ([]byte, error)
}
