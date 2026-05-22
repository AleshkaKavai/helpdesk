package config

import (
	"testing"
)

func TestLoadConfig(t *testing.T) {
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("Error loading config: %v", err)
	}

	// Проверяем основные параметры
	if cfg.Database.Connection == "" {
		t.Fatal("Database connection is empty")
	}

	if cfg.Server.Port == "" {
		t.Fatal("Server port is empty")
	}

	if cfg.Mail.GmailQuery == "" {
		t.Fatal("Gmail query is empty")
	}

	if cfg.LogConfig.Level == "" {
		t.Fatal("Log level is empty")
	}

	t.Logf("Config loaded successfully:")
	t.Logf("  Database: %s", cfg.Database.Connection)
	t.Logf("  Server Port: %s", cfg.Server.Port)
	t.Logf("  Log Level: %s", cfg.LogConfig.Level)
}

func TestMailConfig(t *testing.T) {
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("Error loading config: %v", err)
	}

	if cfg.Mail.ReadMail == "" {
		t.Fatal("ReadMail is empty")
	}

	if cfg.Mail.SendChat == "" {
		t.Fatal("SendChat is empty")
	}

	if cfg.Mail.PollInterval == "" {
		t.Fatal("PollInterval is empty")
	}

	t.Logf("Mail config:")
	t.Logf("  Gmail Query: %s", cfg.Mail.GmailQuery)
	t.Logf("  File Path: %s", cfg.Mail.FilePath)
	t.Logf("  Poll Interval: %s", cfg.Mail.PollInterval)
	t.Logf("  Read Mail: %s", cfg.Mail.ReadMail)
}
