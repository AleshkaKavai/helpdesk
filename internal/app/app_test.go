package app

import (
	"context"
	"testing"

	"github.com/alexeidkl/helpdesk/internal/config"
	"github.com/alexeidkl/helpdesk/internal/db"
	"github.com/alexeidkl/helpdesk/internal/logger"
)

func TestNewAppWithMockDB(t *testing.T) {
	// Инициализируем логгер
	logCfg := config.LogConfig{
		Level:     "debug",
		LogType:   "json",
		LogOutput: "file",
	}
	log, err := logger.InitLogger(logCfg)
	if err != nil {
		t.Fatalf("Failed to init logger: %v", err)
	}
	defer log.Close()

	// Инициализируем конфиг
	cfg := &config.Config{
		LogConfig: logCfg,
	}

	// Создаём приложение с mock БД
	mock := db.NewMockConnection()
	op := WithDatabase(mock)
	ctx := context.Background()
	app, err := NewApp(ctx, log, cfg, op)
	if err != nil {
		t.Fatalf("Failed to create app: %v", err)
	}

	if app == nil {
		t.Fatal("App is nil")
	}

	if app.DB == nil {
		t.Fatal("DB is nil")
	}

	if app.Logger == nil {
		t.Fatal("Logger is nil")
	}

	if app.Config == nil {
		t.Fatal("Config is nil")
	}
}

func TestAppRunWithMockDB(t *testing.T) {
	logCfg := config.LogConfig{
		Level:     "debug",
		LogType:   "json",
		LogOutput: "file",
	}
	log, _ := logger.InitLogger(logCfg)
	defer log.Close()

	cfg := &config.Config{
		LogConfig: logCfg,
	}
	// Создаём приложение без БД (так как Run теперь требует OAuth)
	app, err := NewAppNoDB(log, cfg)
	if err != nil {
		t.Fatalf("Failed to create app: %v", err)
	}

	// Run теперь требует OAuth и Gmail, поэтому этот тест только проверяет создание
	// Для полноценного тестирования Run нужны моки для OAuth и Gmail
	if app == nil {
		t.Fatal("App is nil")
	}
}

func TestAppShutdown(t *testing.T) {
	ctx := context.Background()

	logCfg := config.LogConfig{
		Level:     "debug",
		LogType:   "json",
		LogOutput: "file",
	}
	log, _ := logger.InitLogger(logCfg)
	defer log.Close()

	cfg := &config.Config{
		LogConfig: logCfg,
	}

	// Создаём приложение с mock БД
	mock := db.NewMockConnection()
	op := WithDatabase(mock)
	app, err := NewApp(ctx, log, cfg, op)
	if err != nil {
		t.Fatalf("Failed to create app: %v", err)
	}

	err = app.Shutdown(ctx)
	if err != nil {
		t.Fatalf("Shutdown failed: %v", err)
	}
}

func TestAppDBPing(t *testing.T) {
	ctx := context.Background()

	logCfg := config.LogConfig{
		Level:     "debug",
		LogType:   "json",
		LogOutput: "file",
	}
	log, _ := logger.InitLogger(logCfg)
	defer log.Close()

	cfg := &config.Config{
		LogConfig: logCfg,
	}

	// Создаём приложение с mock БД
	mock := db.NewMockConnection()
	op := WithDatabase(mock)
	app, err := NewApp(ctx, log, cfg, op)
	if err != nil {
		t.Fatalf("Failed to create app: %v", err)
	}

	// Проверяем ping с type assertion
	dbConn, ok := app.DB.(db.Connection)
	if !ok {
		t.Fatal("DB does not implement db.Connection interface")
	}

	err = dbConn.Ping(ctx)
	if err != nil {
		t.Fatalf("DB Ping failed: %v", err)
	}

	// Симулируем ошибку ping
	mock.ShouldFailPing = true
	err = dbConn.Ping(ctx)
	if err == nil {
		t.Fatal("Expected ping error when ShouldFailPing is true")
	}
}
