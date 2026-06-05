package app

import (
	"context"
	"io"

	"github.com/alexeidkl/helpdesk/internal/config"
	"github.com/alexeidkl/helpdesk/internal/forwarder"
	"github.com/alexeidkl/helpdesk/internal/logger"
	"github.com/alexeidkl/helpdesk/internal/mail"
	"github.com/alexeidkl/helpdesk/internal/oauth"
)

// App represents the application root object used by the methods in this file.
type App struct {
	// Logger is a structured logger interface used throughout this file.
	Logger *logger.CloseableLogger

	// DB holds the database resource; it can be closed via io.Closer.
	DB interface{}

	// Config contains runtime and helpdesk configuration used by the app.
	Config *config.Config

	// Mail processor for handling email operations
	mailProcessor *mail.Processor
}

// Shutdown gracefully closes all app resources
func (a *App) Shutdown(ctx context.Context) error {
	a.Logger.Info("Shutting down app")

	// Закрываем соединение с БД используя io.Closer интерфейс
	if a.DB != nil {
		if closer, ok := a.DB.(io.Closer); ok {
			if err := closer.Close(); err != nil {
				a.Logger.Error("Failed to close database connection", "error", err)
				return err
			}
		}
	}

	return nil
}

// Run запускает приложение (инициализация) и стартует пересылку почты
func (a *App) Run(ctx context.Context) error {
	a.Logger.Info("App started")

	var mailClient mail.MailClient
	var err error

	// Initialize mail client based on provider
	if a.Config.Helpdesk.MailProvider == "imap" {
		a.Logger.Info("Initializing IMAP mail client")
		// IMAP doesn't need OAuth
		mailClient, err = mail.NewMailClient(ctx, a.Config, a.Logger, nil)
	} else {
		a.Logger.Info("Initializing Gmail OAuth client")
		// Gmail needs OAuth
		oauthClient, err := oauth.CreateOAuthClient(ctx, a.Logger, a.Config)
		if err != nil {
			a.Logger.Error("Failed to create OAuth client", "error", err)
			return err
		}
		a.Logger.Info("OAuth client created successfully")
		mailClient, err = mail.NewMailClient(ctx, a.Config, a.Logger, oauthClient)
		if err != nil {
			a.Logger.Error("Failed to create mail client", "error", err)
			return err
		}
	}

	if err != nil {
		return err
	}

	a.Logger.Info("Mail client initialized successfully")

	// Initialize forwarder client
	forwarderClient := forwarder.NewClient(a.Config.Helpdesk.ForwardEndpoint, a.Logger)

	// Initialize mail processor
	a.mailProcessor = mail.NewProcessor(mailClient, forwarderClient, a.Logger, a.Config)

	a.Logger.Info("Starting mail processing loop")
	// Start mail processing loop
	return a.mailProcessor.ProcessMailLoop(ctx)
}
