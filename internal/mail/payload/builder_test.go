package payload

import (
	"testing"
)

func TestBuildPayload_IncludesSubject(t *testing.T) {
	subject := "Test Subject"
	payload := BuildPayload(subject, "Hello body", []HeaderInfo{{Key: "From", Value: "sender@example.com"}}, nil, "<p>Hello</p>")

	data, ok := payload["data"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected payload data to be a map, got %T", payload["data"])
	}

	gotSubject, ok := data["subject"].(string)
	if !ok {
		t.Fatalf("expected subject to be a string, got %T", data["subject"])
	}

	if gotSubject != subject {
		t.Fatalf("expected subject %q, got %q", subject, gotSubject)
	}
}
