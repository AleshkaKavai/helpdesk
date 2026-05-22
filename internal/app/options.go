package app

import (
	"context"

	"github.com/alexeidkl/helpdesk/internal/config"
	"github.com/alexeidkl/helpdesk/internal/db"
	"github.com/alexeidkl/helpdesk/internal/logger"
)

// Option является функцией для конфигурирования App
type Option func(*App) error

// WithDatabase устанавливает кастомный Repository (полезно для тестов)
func WithDatabase(repository db.Repository) Option {
	return func(a *App) error {
		a.DB = repository
		return nil
	}
}

// WithLogger устанавливает кастомный logger
func WithLogger(log *logger.CloseableLogger) Option {
	return func(a *App) error {
		a.Logger = log
		return nil
	}
}

// WithConfig устанавливает кастомную конфигурацию
func WithConfig(cfg *config.Config) Option {
	return func(a *App) error {
		a.Config = cfg
		return nil
	}
}

// NewApp создаёт новое приложение с опциональной инициализацией БД
// Если WithDatabase не передан, будет создано подключение к БД из конфигурации
func NewApp(ctx context.Context, log *logger.CloseableLogger, cfg *config.Config, opts ...Option) (*App, error) {
	app := &App{
		Logger: log,
		Config: cfg,
		DB:     nil,
	}

	// Применяем опции
	for _, opt := range opts {
		if err := opt(app); err != nil {
			return nil, err
		}
	}

	// Если БД не установлена опцией, инициализируем из конфига
	if app.DB == nil {
		connection, err := db.NewFirebirdConnection(cfg.Database.Connection)
		if err != nil {
			return nil, err
		}

		// Проверяем соединение
		if err := connection.Ping(ctx); err != nil {
			connection.Close()
			return nil, err
		}

		app.DB = connection
	}

	return app, nil
}

// NewAppNoDB создаёт приложение без инициализации БД
// Полезно для операций, не требующих доступ к БД
func NewAppNoDB(log *logger.CloseableLogger, cfg *config.Config, opts ...Option) (*App, error) {
	app := &App{
		Logger: log,
		Config: cfg,
		DB:     nil,
	}

	// Применяем опции (кроме WithDatabase)
	for _, opt := range opts {
		if err := opt(app); err != nil {
			return nil, err
		}
	}

	return app, nil
}
