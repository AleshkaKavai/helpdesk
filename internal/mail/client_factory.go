package mail

import (
	"context"
	"fmt"
	"net/http"

	"github.com/alexeidkl/helpdesk/internal/config"
)

// NewMailClient creates appropriate mail client based on configuration
func NewMailClient(ctx context.Context, cfg *config.Config, oauthClient *http.Client) (MailClient, error) {
	provider := cfg.Helpdesk.MailProvider
	if provider == "" {
		provider = "gmail" // default to gmail for backward compatibility
	}

	switch provider {
	case "gmail":
		return NewGmailClientFromConfig(ctx, cfg, oauthClient)
	case "imap":
		return NewIMAPClientFromConfig(cfg)
	default:
		return nil, fmt.Errorf("unknown mail provider: %s", provider)
	}
}

// NewGmailClientFromConfig creates Gmail client from config
func NewGmailClientFromConfig(ctx context.Context, cfg *config.Config, oauthClient *http.Client) (MailClient, error) {
	if oauthClient == nil {
		return nil, fmt.Errorf("oauth client is required for Gmail provider")
	}
	return NewGmailClient(oauthClient)
}

// NewIMAPClientFromConfig creates IMAP client from config
func NewIMAPClientFromConfig(cfg *config.Config) (MailClient, error) {
	if cfg.Helpdesk.ImapServer == "" {
		return nil, fmt.Errorf("imap_server not configured")
	}
	if cfg.Helpdesk.ImapUsername == "" {
		return nil, fmt.Errorf("imap_username not configured")
	}
	if cfg.Helpdesk.ImapPassword == "" {
		return nil, fmt.Errorf("imap_password not configured")
	}

	imapConfig := &IMAPClientConfig{
		Server:   cfg.Helpdesk.ImapServer,
		Username: cfg.Helpdesk.ImapUsername,
		Password: cfg.Helpdesk.ImapPassword,
		UseTLS:   cfg.Helpdesk.ImapUseTLS,
		Insecure: cfg.Helpdesk.ImapInsecure,
		Folder:   cfg.Helpdesk.MailFolder,
	}

	return NewIMAPClient(imapConfig), nil
}
