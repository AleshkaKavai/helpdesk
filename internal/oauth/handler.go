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
	urlCh  chan string
	once   chan struct{} // Signals when callback has been processed
	logger *logger.CloseableLogger
}

func (h *CallbackHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.logger.Debug("ServeHTTP called", "method", r.Method, "path", r.URL.Path, "remote_addr", r.RemoteAddr)

	select {
	case <-h.once:
		// Already processed, ignore
		h.logger.Warn("Callback already processed, ignoring duplicate request")
		http.Error(w, AuthCallbackFailureMsg, http.StatusConflict)
		return
	default:
	}

	// Build full URL preserving query parameters
	// Google may redirect to http://localhost/ or http://localhost:8080/
	// We need to normalize this
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	fullURL := fmt.Sprintf("%s://%s%s", scheme, r.Host, r.URL.String())

	h.logger.Info("OAuth callback URL received", "url", fullURL, "scheme", scheme, "host", r.Host)

	select {
	case h.urlCh <- fullURL:
		h.logger.Debug("URL sent to channel successfully")
		close(h.once) // Signal that we've processed the callback
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(AuthCallbackSuccessMsg))
		h.logger.Info("OAuth callback processed successfully", "response_sent", AuthCallbackSuccessMsg)
	default:
		// Channel was closed or full
		h.logger.Error("Failed to send callback URL to channel (channel full or closed)")
		http.Error(w, AuthCallbackFailureMsg, http.StatusInternalServerError)
	}
}

// NewAuthCodeReader creates a callback handler for OAuth authorization
func NewAuthCodeReader(logger *logger.CloseableLogger) auth.AuthCodeReader {
	return func(prompt string) (string, error) {
		logger.Info("NewAuthCodeReader: Starting OAuth authorization flow", "timeout", DefaultAuthTimeout.String())
		logger.Console(prompt)
		logger.Debug("OAuth authorization started", "timeout", DefaultAuthTimeout.String(), "server_port", AuthServerPort)

		handler := &CallbackHandler{
			urlCh:  make(chan string, 1),
			once:   make(chan struct{}),
			logger: logger,
		}
		logger.Debug("Created CallbackHandler", "has_logger", true)

		mux := http.NewServeMux()
		mux.Handle(AuthCallbackPath, handler)
		logger.Debug("Registered HTTP handler", "path", AuthCallbackPath)

		server := &http.Server{
			Addr:         AuthServerPort,
			Handler:      mux,
			ReadTimeout:  AuthServerShutdownTimeout,
			WriteTimeout: AuthServerShutdownTimeout,
			IdleTimeout:  AuthServerShutdownTimeout,
		}
		logger.Debug("Created HTTP server", "addr", AuthServerPort, "timeouts", fmt.Sprintf("read=%v, write=%v, idle=%v", AuthServerShutdownTimeout, AuthServerShutdownTimeout, AuthServerShutdownTimeout))

		// Start server in goroutine with proper cleanup
		serverErrors := make(chan error, 1)
		go func() {
			logger.Info("OAuth server starting", "addr", AuthServerPort)
			if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				logger.Error("OAuth server ListenAndServe error", "error", err, "server_addr", AuthServerPort)
				serverErrors <- err
			} else {
				logger.Debug("OAuth server stopped normally")
			}
		}()

		// Give server time to start
		logger.Debug("Waiting for server startup", "sleep_duration", "100ms")
		time.Sleep(100 * time.Millisecond)
		logger.Debug("Server startup wait completed")

		// Wait for callback or timeout
		defer func() {
			logger.Debug("Entering defer: shutting down OAuth server")
			shutdownCtx, cancel := context.WithTimeout(context.Background(), AuthServerShutdownTimeout)
			defer cancel()
			if err := server.Shutdown(shutdownCtx); err != nil {
				logger.Warn("OAuth server shutdown error", "error", err)
			} else {
				logger.Debug("OAuth server shut down successfully")
			}
			close(handler.urlCh)
			logger.Debug("Handler urlCh closed")
		}()

		logger.Debug("Waiting for OAuth callback or timeout", "timeout", DefaultAuthTimeout.String())
		select {
		case fullURL := <-handler.urlCh:
			logger.Debug("OAuth callback received from channel", "url_length", len(fullURL))
			code, err := extractAuthCode(fullURL)
			if err != nil {
				logger.Error("Failed to extract auth code", "error", err, "url", fullURL)
				return "", err
			}
			logger.Info("Authorization code extracted successfully", "code_length", len(code))
			return code, nil

		case err := <-serverErrors:
			logger.Error("OAuth server encountered error", "error", err)
			return "", fmt.Errorf("server error: %w", err)

		case <-time.After(DefaultAuthTimeout):
			logger.Warn("OAuth callback timeout reached", "timeout", DefaultAuthTimeout.String())
			logger.Console("\n" + AuthTimeoutFallbackMsg)
			logger.Info("Falling back to stdin input")
			return readAuthCodeFromStdin()
		}
	}
}

// extractAuthCode extracts authorization code from callback URL
func extractAuthCode(fullURL string) (string, error) {
	fmt.Printf("[DEBUG] extractAuthCode: Parsing URL: %s\n", fullURL)
	u, err := url.Parse(fullURL)
	if err != nil {
		fmt.Printf("[ERROR] extractAuthCode: Failed to parse URL: %v\n", err)
		return "", fmt.Errorf("parse URL: %w", err)
	}
	fmt.Printf("[DEBUG] extractAuthCode: URL parsed successfully, scheme=%s, host=%s, path=%s\n", u.Scheme, u.Host, u.Path)

	// Check for error first
	if errMsg := u.Query().Get("error"); errMsg != "" {
		errorDesc := u.Query().Get("error_description")
		fmt.Printf("[ERROR] extractAuthCode: OAuth error detected: %s\n", errMsg)
		if errorDesc != "" {
			fmt.Printf("[ERROR] extractAuthCode: Error description: %s\n", errorDesc)
			return "", fmt.Errorf("OAuth error: %s - %s", errMsg, errorDesc)
		}
		return "", fmt.Errorf("OAuth error: %s", errMsg)
	}
	fmt.Printf("[DEBUG] extractAuthCode: No OAuth error in query\n")

	code := u.Query().Get("code")
	fmt.Printf("[DEBUG] extractAuthCode: Authorization code extracted, length=%d\n", len(code))
	if code == "" {
		fmt.Printf("[ERROR] extractAuthCode: No authorization code in callback URL: %s\n", fullURL)
		return "", fmt.Errorf("no authorization code in callback URL: %s", fullURL)
	}

	fmt.Printf("[DEBUG] extractAuthCode: Successfully extracted code\n")
	return code, nil
}

// readAuthCodeFromStdin prompts user to enter code manually
func readAuthCodeFromStdin() (string, error) {
	fmt.Println("[INFO] readAuthCodeFromStdin: Prompting user for manual code entry")
	var code string
	fmt.Println(AuthManualEntryMsg)
	fmt.Printf("[DEBUG] readAuthCodeFromStdin: Waiting for input...\n")
	if _, err := fmt.Scan(&code); err != nil {
		fmt.Printf("[ERROR] readAuthCodeFromStdin: Failed to read from stdin: %v\n", err)
		return "", fmt.Errorf("read from stdin: %w", err)
	}
	fmt.Printf("[DEBUG] readAuthCodeFromStdin: Code received, length=%d\n", len(code))
	fmt.Printf("[INFO] readAuthCodeFromStdin: Successfully read code from stdin\n")
	return code, nil
}

// GetTokenPath determines the full path for storing OAuth token
func GetTokenPath(cfg *config.Config, logger *logger.CloseableLogger) (string, error) {
	logger.Info("GetTokenPath: Starting token path determination")
	tokenDir := cfg.Token.Path
	tokenName := cfg.Token.Name
	logger.Debug("GetTokenPath: Config values", "token_dir", tokenDir, "token_name", tokenName)

	if tokenName == "" {
		tokenName = DefaultTokenFileName
		logger.Debug("GetTokenPath: Using default token name", "name", DefaultTokenFileName)
	}

	// Get executable directory as base
	logger.Debug("GetTokenPath: Getting executable path")
	exePath, err := os.Executable()
	if err != nil {
		logger.Error("GetTokenPath: Cannot get executable path", "error", err)
		return "", fmt.Errorf("cannot get executable path: %w", err)
	}
	exeDir := filepath.Dir(exePath)
	logger.Debug("GetTokenPath: Executable directory found", "path", exeDir)

	// Determine base directory for token file
	var baseDir string
	if tokenDir == "" {
		// No directory specified - place next to binary
		baseDir = exeDir
		logger.Debug("GetTokenPath: No token dir specified, using executable directory")
	} else if filepath.IsAbs(tokenDir) {
		// Absolute path - use as is
		baseDir = tokenDir
		logger.Debug("GetTokenPath: Token dir is absolute path", "path", tokenDir)
	} else {
		// Relative path - relative to binary directory
		baseDir = filepath.Join(exeDir, tokenDir)
		logger.Debug("GetTokenPath: Token dir is relative, joining with exe directory", "relative", tokenDir, "joined", baseDir)
	}

	fullPath := filepath.Join(baseDir, tokenName)
	logger.Debug("GetTokenPath: Computed full path", "path", fullPath)

	// Create directory if it doesn't exist
	logger.Debug("GetTokenPath: Creating directory structure", "dir", filepath.Dir(fullPath), "perm", fmt.Sprintf("0%o", DefaultTokenDirPerm))
	if err := os.MkdirAll(filepath.Dir(fullPath), DefaultTokenDirPerm); err != nil {
		logger.Error("GetTokenPath: Cannot create token directory", "error", err, "dir", filepath.Dir(fullPath))
		return "", fmt.Errorf("cannot create token directory: %w", err)
	}
	logger.Debug("GetTokenPath: Directory created successfully")
	logger.Info("GetTokenPath: Token path determined", "path", fullPath)
	return fullPath, nil
}

// CreateOAuthClient creates an OAuth token source and client
func CreateOAuthClient(ctx context.Context, logger *logger.CloseableLogger, cfg *config.Config) (*http.Client, error) {
	logger.Info("CreateOAuthClient: Starting OAuth client creation")

	logger.Debug("CreateOAuthClient: Getting token path")
	tokPath, err := GetTokenPath(cfg, logger)
	if err != nil {
		logger.Error("CreateOAuthClient: Failed to get token path", "error", err)
		return nil, fmt.Errorf("get token path: %w", err)
	}
	logger.Debug("CreateOAuthClient: Token path obtained", "path", tokPath)

	logger.Debug("CreateOAuthClient: Loading OAuth config from file")
	oauthCfg, err := auth.LoadConfigFromFile(ctx, "helpdesk.json", GmailAuthScope)
	if err != nil {
		logger.Error("CreateOAuthClient: Failed to load OAuth config", "error", err)
		return nil, fmt.Errorf("load auth config: %w", err)
	}
	logger.Debug("CreateOAuthClient: OAuth config loaded successfully")

	logger.Debug("CreateOAuthClient: Creating auth code reader")
	authReader := NewAuthCodeReader(logger)
	logger.Debug("CreateOAuthClient: Auth code reader created")

	logger.Debug("CreateOAuthClient: Loading token source", "token_path", tokPath, "force_reauth", cfg.Helpdesk.ForceReauthenticate, "expected_email", cfg.Helpdesk.ExpectedEmail)
	ts, err := auth.LoadTokenSource(
		ctx, logger, oauthCfg, tokPath, authReader,
		cfg.Helpdesk.ForceReauthenticate,
		cfg.Helpdesk.ExpectedEmail,
	)
	if err != nil {
		logger.Error("CreateOAuthClient: Failed to load token source", "error", err)
		return nil, fmt.Errorf("get token source: %w", err)
	}
	logger.Debug("CreateOAuthClient: Token source loaded successfully")

	logger.Debug("CreateOAuthClient: Creating OAuth2 HTTP client")
	client := oauth2.NewClient(ctx, ts)
	logger.Info("CreateOAuthClient: OAuth client created successfully")
	return client, nil
}
