package oauth

import (
	"strings"
	"testing"
)

func TestExtractAuthCode_Success(t *testing.T) {
	url := "http://localhost/?code=some-test-code-123"
	code, err := extractAuthCode(nil, url)
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if code != "some-test-code-123" {
		t.Fatalf("expected code %q, got %q", "some-test-code-123", code)
	}
}

func TestExtractAuthCode_OAuthError(t *testing.T) {
	url := "http://localhost/?error=access_denied&error_description=User+denied+access"
	_, err := extractAuthCode(nil, url)
	if err == nil {
		t.Fatal("expected error for OAuth failure, got nil")
	}
	if !strings.Contains(err.Error(), "access_denied") {
		t.Fatalf("expected access_denied error, got %v", err)
	}
}

func TestExtractAuthCode_NoCode(t *testing.T) {
	url := "http://localhost/"
	_, err := extractAuthCode(nil, url)
	if err == nil {
		t.Fatal("expected error for missing code, got nil")
	}
	if !strings.Contains(err.Error(), "no authorization code") {
		t.Fatalf("expected missing code error, got %v", err)
	}
}
