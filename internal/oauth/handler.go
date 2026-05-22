package oauth

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/alexeidkl/helpdesk/internal/auth"
	"github.com/alexeidkl/helpdesk/internal/config"
	"github.com/alexeidkl/helpdesk/internal/logger"
	"golang.org/x/oauth2"
)

const (
	DefaultAuthTimeout        = 3 * time.Minute
	AuthServerPort            = ":8080"
	AuthServerHost            = "localhost"
	AuthCallbackPath          = "/"
	GmailAuthScope            = "https://www.googleapis.com/auth/gmail.modify"
	AuthServerShutdownTimeout = 5 * time.Second
	AuthCallbackSuccessMsg    = "✓ Код получен. Авторизация успешна. Закройте окно."
	AuthCallbackFailureMsg    = "✗ Ошибка авторизации. Пожалуйста, попробуйте снова."
	AuthTimeoutFallbackMsg    = "⏱ Timeout waiting for browser callback. Using stdin fallback..."
	AuthManualEntryMsg        = "Enter authorization code manually:"
	DefaultTokenFileName      = "token.json"
	DefaultTokenDirPerm       = 0755
)

// CallbackHandler handles OAuth callback with proper channel management
type CallbackHandler struct {
	urlCh chan string
	once  chan struct{} // Signals when callback has been processed
}

func (h *CallbackHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	select {
	case <-h.once:
		// Already processed, ignore
		http.Error(w, AuthCallbackFailureMsg, http.StatusConflict)
		return
	default:
	}

	fullURL := "http://" + AuthServerHost + r.URL.String()
	select {
	case h.urlCh <- fullURL:
		close(h.once) // Signal that we've processed the callback
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(AuthCallbackSuccessMsg))
	default:
		// Channel was closed or full
		http.Error(w, AuthCallbackFailureMsg, http.StatusInternalServerError)
	}
}

// NewAuthCodeReader creates a callback handler for OAuth authorization
func NewAuthCodeReader(logger *logger.CloseableLogger) auth.AuthCodeReader {
	return func(prompt string) (string, error) {
		logger.Console(prompt)

		handler := &CallbackHandler{
			urlCh: make(chan string, 1),
			once:  make(chan struct{}),
		}

		mux := http.NewServeMux()
		mux.Handle(AuthCallbackPath, handler)

		server := &http.Server{
			Addr:         AuthServerPort,
			Handler:      mux,
			ReadTimeout:  AuthServerShutdownTimeout,
			WriteTimeout: AuthServerShutdownTimeout,
			IdleTimeout:  AuthServerShutdownTimeout,
		}

		// Start server in goroutine with proper cleanup
		serverErrors := make(chan error, 1)
		go func() {
			if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				serverErrors <- err
			}
		}()

		// Wait for callback or timeout
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), AuthServerShutdownTimeout)
			defer cancel()
			server.Shutdown(shutdownCtx) // nolint: errcheck
			close(handler.urlCh)
		}()

		select {
		case fullURL := <-handler.urlCh:
			return extractAuthCode(fullURL)

		case err := <-serverErrors:
			return "", fmt.Errorf("server error: %w", err)

		case <-time.After(DefaultAuthTimeout):
			logger.Console("\n" + AuthTimeoutFallbackMsg)
			return readAuthCodeFromStdin()
		}
	}
}

// extractAuthCode extracts authorization code from callback URL
func extractAuthCode(fullURL string) (string, error) {
	u, err := url.Parse(fullURL)
	if err != nil {
		return "", fmt.Errorf("parse URL: %w", err)
	}

	code := u.Query().Get("code")
	if code == "" {
		if errMsg := u.Query().Get("error"); errMsg != "" {
			return "", fmt.Errorf("OAuth error: %s", errMsg)
		}
		return "", fmt.Errorf("no authorization code in callback URL")
	}

	return code, nil
}

// readAuthCodeFromStdin prompts user to enter code manually
func readAuthCodeFromStdin() (string, error) {
	var code string
	fmt.Println(AuthManualEntryMsg)
	if _, err := fmt.Scan(&code); err != nil {
		return "", fmt.Errorf("read from stdin: %w", err)
	}
	return code, nil
}

// GetTokenPath determines the full path for storing OAuth token
func GetTokenPath(cfg *config.Config) (string, error) {
	tokenDir := cfg.Token.Path
	tokenName := cfg.Token.Name

	if tokenName == "" {
		tokenName = DefaultTokenFileName
	}

	// Get executable directory as base
	exePath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("cannot get executable path: %w", err)
	}
	exeDir := filepath.Dir(exePath)

	// Determine base directory for token file
	var baseDir string
	if tokenDir == "" {
		// No directory specified - place next to binary
		baseDir = exeDir
	} else if filepath.IsAbs(tokenDir) {
		// Absolute path - use as is
		baseDir = tokenDir
	} else {
		// Relative path - relative to binary directory
		baseDir = filepath.Join(exeDir, tokenDir)
	}

	fullPath := filepath.Join(baseDir, tokenName)

	// Create directory if it doesn't exist
	if err := os.MkdirAll(filepath.Dir(fullPath), DefaultTokenDirPerm); err != nil {
		return "", fmt.Errorf("cannot create token directory: %w", err)
	}

	return fullPath, nil
}

// CreateOAuthClient creates an OAuth token source and client
func CreateOAuthClient(ctx context.Context, logger *logger.CloseableLogger, cfg *config.Config) (*http.Client, error) {
	tokPath, err := GetTokenPath(cfg)
	if err != nil {
		return nil, fmt.Errorf("get token path: %w", err)
	}

	oauthCfg, err := auth.LoadConfigFromFile(ctx, "helpdesk.json", GmailAuthScope)
	if err != nil {
		return nil, fmt.Errorf("load auth config: %w", err)
	}

	authReader := NewAuthCodeReader(logger)
	ts, err := auth.LoadTokenSource(
		ctx, logger, oauthCfg, tokPath, authReader,
		cfg.Helpdesk.ForceReauthenticate,
		cfg.Helpdesk.ExpectedEmail,
	)
	if err != nil {
		return nil, fmt.Errorf("get token source: %w", err)
	}

	return oauth2.NewClient(ctx, ts), nil
}
