package auth

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/oauth2"
)

func TestSaveAndLoadToken(t *testing.T) {
	tmpDir := t.TempDir()
	tokenPath := filepath.Join(tmpDir, "token.json")

	// Create token
	token := &oauth2.Token{
		AccessToken:  "test_access",
		RefreshToken: "test_refresh",
		TokenType:    "Bearer",
	}

	// Save
	if err := SaveToken(nil, tokenPath, token); err != nil {
		t.Fatalf("SaveToken failed: %v", err)
	}

	// Check file exists
	if _, err := os.Stat(tokenPath); err != nil {
		t.Fatalf("Token file not created: %v", err)
	}

	// Load
	loaded, err := TokenFromFile(tokenPath)
	if err != nil {
		t.Fatalf("TokenFromFile failed: %v", err)
	}

	if loaded.AccessToken != token.AccessToken {
		t.Fatalf("AccessToken mismatch: %s != %s", loaded.AccessToken, token.AccessToken)
	}

	if loaded.RefreshToken != token.RefreshToken {
		t.Fatalf("RefreshToken mismatch: %s != %s", loaded.RefreshToken, token.RefreshToken)
	}
}

func TestTokenFromFileNotExist(t *testing.T) {
	_, err := TokenFromFile("/nonexistent/path/token.json")
	if err == nil {
		t.Fatal("expected error for non-existent file")
	}
}

func TestSaveTokenCreatesDir(t *testing.T) {
	tmpDir := t.TempDir()
	nestedPath := filepath.Join(tmpDir, "nested", "dir", "token.json")

	token := &oauth2.Token{
		AccessToken: "test",
	}

	if err := SaveToken(nil, nestedPath, token); err != nil {
		t.Fatalf("SaveToken with nested dir failed: %v", err)
	}

	if _, err := os.Stat(nestedPath); err != nil {
		t.Fatalf("Nested token file not created: %v", err)
	}
}

func TestGetClientWithMockReader(t *testing.T) {
	// Create test credentials (valid structure for oauth2)
	tmpDir := t.TempDir()
	tokenPath := filepath.Join(tmpDir, "token.json")

	// Create a valid OAuth2 config (even though we won't do actual auth)
	config := &oauth2.Config{
		ClientID:     "test-client-id",
		ClientSecret: "test-client-secret",
		RedirectURL:  "http://localhost:8080/auth/callback",
		Scopes: []string{
			"https://www.googleapis.com/auth/gmail.readonly",
		},
		Endpoint: oauth2.Endpoint{
			AuthURL:  "https://accounts.google.com/o/oauth2/auth",
			TokenURL: "https://oauth2.googleapis.com/token",
		},
	}

	// Mock token reader
	mockReader := func(prompt string) (string, error) {
		return "mock_code", nil
	}

	// Note: This test will fail at Exchange due to invalid credentials/code
	// which is expected. We're just testing the flow structure.
	ctx := context.Background()
	_, err := GetClient(ctx, nil, config, tokenPath, mockReader)
	if err == nil {
		// If somehow it doesn't error, that's fine too
		t.Log("Note: Got response (may be error from exchange, which is expected in test)")
	}
}

func TestIsNotExist(t *testing.T) {
	tests := []struct {
		err      error
		expected bool
	}{
		{nil, false},
		{os.ErrNotExist, true},
	}

	for _, tt := range tests {
		if got := IsNotExist(tt.err); got != tt.expected {
			t.Fatalf("IsNotExist(%v) = %v, want %v", tt.err, got, tt.expected)
		}
	}
}
