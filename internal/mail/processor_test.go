package mail

import (
	"testing"
)

func TestProcessor_convertMapToPayloadData_IncludesSubject(t *testing.T) {
	processor := &Processor{}

	payloadMap := map[string]interface{}{
		"action": "add",
		"data": map[string]interface{}{
			"subject":     "Test Subject",
			"body":        "Body text",
			"body_html":   "<p>Body html</p>",
			"headers":     []map[string]string{},
			"attachments": []map[string]string{},
		},
	}

	result, err := processor.convertMapToPayloadData(payloadMap)
	if err != nil {
		t.Fatalf("convertMapToPayloadData failed: %v", err)
	}

	if result.Data.Subject != "Test Subject" {
		t.Fatalf("expected subject %q, got %q", "Test Subject", result.Data.Subject)
	}
}
