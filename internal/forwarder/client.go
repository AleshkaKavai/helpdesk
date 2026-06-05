package forwarder

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"time"

	"github.com/alexeidkl/helpdesk/internal/config"
	"github.com/alexeidkl/helpdesk/internal/logger"
)

const (
	MaxRetries           = 3
	InitialBackoff       = 1 * time.Second
	MaxBackoff           = 10 * time.Second
	BackoffMultiplier    = 2.0
	DefaultHTTPTimeout   = 30 * time.Second
	StatusCodeOK         = 200
	MaxStatusCodeSuccess = 299
)

// Client handles HTTP communication with forward endpoint
type Client struct {
	endpoint   string
	httpClient *http.Client
	logger     *logger.CloseableLogger
	maxRetries int
}

// NewClient creates new forwarder client with retry support
func NewClient(endpoint string, logger *logger.CloseableLogger) *Client {
	return &Client{
		endpoint: endpoint,
		httpClient: &http.Client{
			Timeout: DefaultHTTPTimeout,
		},
		logger:     logger,
		maxRetries: MaxRetries,
	}
}

// PayloadData represents the JSON data structure to send
type PayloadData struct {
	Action   string             `json:"action"`
	Data     PayloadMessageData `json:"data"`
	MailType string             `json:"mail_type"`
}

type PayloadMessageData struct {
	Subject     string              `json:"subject"`
	Body        string              `json:"body"`
	BodyHTML    string              `json:"body_html"`
	Headers     []map[string]string `json:"headers"`
	Attachments []map[string]string `json:"attachments"`
}

// Forward sends payload with exponential backoff retry
func (fc *Client) Forward(ctx context.Context, cnfg *config.Config, log *logger.CloseableLogger, payload PayloadData) error {
	payload.MailType = cnfg.Helpdesk.MailProvider
	log.Info("Forwarding payload", "payload", payload)
	b, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal payload: %w", err)
	}

	return fc.sendWithRetry(ctx, b)
}

// sendWithRetry implements exponential backoff retry logic
func (fc *Client) sendWithRetry(ctx context.Context, body []byte) error {
	backoff := InitialBackoff
	var lastErr error

	for attempt := 0; attempt <= fc.maxRetries; attempt++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		// Log attempt
		if attempt > 0 {
			fc.logger.Info("Retry attempt %d/%d after backoff %v", attempt, fc.maxRetries, backoff)
		}

		// Try to send
		resp, err := fc.send(ctx, body)
		if err == nil && resp.StatusCode <= MaxStatusCodeSuccess {
			// Success
			fc.logger.Debug("Forward successful", "status", resp.StatusCode)
			return nil
		}

		lastErr = err
		if resp != nil {
			lastErr = fmt.Errorf("http %d", resp.StatusCode)
		}

		// Don't retry if this was the last attempt
		if attempt >= fc.maxRetries {
			break
		}

		// Wait with backoff before retry
		select {
		case <-time.After(backoff):
			// Continue to next attempt
		case <-ctx.Done():
			return ctx.Err()
		}

		// Exponential backoff
		backoff = time.Duration(
			math.Min(
				float64(backoff)*BackoffMultiplier,
				float64(MaxBackoff),
			),
		)
	}

	return fmt.Errorf("forward failed after %d retries: %w", fc.maxRetries, lastErr)
}

// send performs single HTTP POST request
func (fc *Client) send(ctx context.Context, body []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fc.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := fc.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}

	// Read response body for debugging
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		fc.logger.Warn("Failed to read response body: %v", err)
	} else if len(respBody) > 0 {
		fc.logger.Info("Response body", "body", string(respBody))
	}

	return resp, nil
}
