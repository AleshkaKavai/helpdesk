package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/alexeidkl/helpdesk/internal/app"
	"github.com/alexeidkl/helpdesk/internal/config"
	"github.com/alexeidkl/helpdesk/internal/graceful"
	"github.com/alexeidkl/helpdesk/internal/logger"
)

func main() {
	// Контекст, который отменяется при SIGINT/SIGTERM
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatalf("Error loading config: %v", err)
	}

	if cfg.RunConfig.Closed {
		log.Fatal("Application is closed, because RunConfig.Closed is true")
	}

	logger, err := logger.InitLogger(cfg.LogConfig)
	if err != nil {
		log.Fatalf("Error initializing logger: %v", err)
	}
	defer logger.Close()

	// Инициализируем приложение без БД
	application, err := app.NewAppNoDB(logger, cfg)
	if err != nil {
		logger.Error("Failed to initialize application", "error", err)
		logger.Close() // Закрываем логгер перед выходом
		os.Exit(1)
	}

	// Настройки graceful shutdown
	gracefulCfg := graceful.Config{
		RunTimeout:           30 * time.Second,
		ShutdownTimeout:      10 * time.Second,
		ForceShutdownTimeout: 5 * time.Second,
	}

	// Запускаем с graceful shutdown (используем исходный контекст)
	if err := graceful.RunWithShutdown(ctx, application.Run, application.Shutdown, gracefulCfg, logger); err != nil {
		logger.Error("Application terminated with error", "error", err)
		logger.Close() // Закрываем логгер перед выходом
		os.Exit(1)
	} else {
		logger.Info("Application terminated successfully")
	}
}
