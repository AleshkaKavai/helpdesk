package graceful

import (
	"context"
	"fmt"
	"runtime/debug"
	"time"
)

type Logger interface {
	Info(msg string, keysAndValues ...interface{})
	Error(msg string, keysAndValues ...interface{})
}

type Config struct {
	// RunTimeout — максимальное время на завершение Run после сигнала
	RunTimeout time.Duration
	// ShutdownTimeout — таймаут для корректного завершения (когда Run завершился)
	ShutdownTimeout time.Duration
	// ForceShutdownTimeout — таймаут для принудительного завершения (когда Run не уложился)
	ForceShutdownTimeout time.Duration
}

var DefaultConfig = Config{
	RunTimeout:           30 * time.Second,
	ShutdownTimeout:      10 * time.Second,
	ForceShutdownTimeout: 5 * time.Second,
}

// RunWithShutdown ожидает завершения run или отмены ctx,
// затем корректно останавливает приложение.
// Перехват сигналов должен происходить в main!
//
// Возвращаемые ошибки:
// - Если run вернула ошибку, она имеет приоритет и возвращается первой
// - Если run успешна, но shutdown вернула ошибку, возвращается ошибка shutdown
// - Если обе функции успешны, возвращается nil
func RunWithShutdown(
	ctx context.Context,
	run func(ctx context.Context) error,
	shutdown func(ctx context.Context) error,
	cfg Config,
	logger Logger,
) error {
	runErrCh := make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				// Capture stack trace and log via provided logger, then send error
				stack := debug.Stack()
				logger.Error("Run panicked", "panic", r, "stack", string(stack))
				runErrCh <- fmt.Errorf("run panicked: %v", r)
			}
		}()
		runErrCh <- run(ctx)
	}()

	logger.Info("Application started")

	select {
	case err := <-runErrCh:
		// run завершился сам (нормально или с ошибкой)
		if err != nil {
			logger.Error("Run finished with error", "error", err)
		} else {
			logger.Info("Run finished normally")
		}
		shutdownErr := doShutdown(shutdown, cfg.ShutdownTimeout, logger)
		if err != nil {
			return err // Ошибка run имеет приоритет
		}
		return shutdownErr // Если run ok, возвращаем ошибку shutdown (может быть nil)

	case <-ctx.Done():
		logger.Info("Signal received, waiting for Run to finish gracefully...")

		// Создаём контекст с таймаутом для ожидания завершения run
		runCtx, cancel := context.WithTimeout(context.Background(), cfg.RunTimeout)
		defer cancel()

		select {
		case err := <-runErrCh:
			// Run завершился вовремя
			if err != nil {
				logger.Error("Run finished with error after signal", "error", err)
			} else {
				logger.Info("Run finished after signal")
			}
			shutdownErr := doShutdown(shutdown, cfg.ShutdownTimeout, logger)
			if err != nil {
				return err // Ошибка run имеет приоритет
			}
			return shutdownErr // Если run ok, возвращаем ошибку shutdown (может быть nil)

		case <-runCtx.Done():
			// RunTimeout истёк, Run не завершился
			logger.Error("Run did not finish within timeout, forcing shutdown")
			shutdownErr := doShutdown(shutdown, cfg.ForceShutdownTimeout, logger)
			// Возвращаем ошибку timeout, но если есть ошибка shutdown, логируем её отдельно
			if shutdownErr != nil {
				logger.Error("Forced shutdown also failed", "error", shutdownErr)
			}
			return fmt.Errorf("graceful shutdown timed out after %v", cfg.RunTimeout)
		}
	}
}

// doShutdown вызывает shutdown с заданным таймаутом и логирует результат
func doShutdown(shutdown func(ctx context.Context) error, timeout time.Duration, logger Logger) error {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := shutdown(shutdownCtx); err != nil {
		logger.Error("Shutdown error", "error", err)
		return err
	}
	return nil
}
