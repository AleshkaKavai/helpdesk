package graceful

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// MockLogger для тестирования логирования
type MockLogger struct {
	InfoCalls  []string
	ErrorCalls []string
}

func (m *MockLogger) Info(msg string, keysAndValues ...interface{}) {
	m.InfoCalls = append(m.InfoCalls, msg)
}

func (m *MockLogger) Error(msg string, keysAndValues ...interface{}) {
	m.ErrorCalls = append(m.ErrorCalls, msg)
}

func TestRunWithShutdown_NormalCompletion(t *testing.T) {
	logger := &MockLogger{}

	run := func(ctx context.Context) error {
		return nil
	}

	shutdown := func(ctx context.Context) error {
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := Config{
		RunTimeout:           5 * time.Second,
		ShutdownTimeout:      2 * time.Second,
		ForceShutdownTimeout: 1 * time.Second,
	}

	err := RunWithShutdown(ctx, run, shutdown, cfg, logger)

	if err != nil {
		t.Errorf("expected no error, got %v", err)
	}

	if len(logger.ErrorCalls) > 0 {
		t.Errorf("expected no errors logged, got %v", logger.ErrorCalls)
	}
}

func TestRunWithShutdown_RunReturnsError(t *testing.T) {
	logger := &MockLogger{}
	runErr := errors.New("run failed")

	run := func(ctx context.Context) error {
		return runErr
	}

	shutdown := func(ctx context.Context) error {
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := Config{
		RunTimeout:           5 * time.Second,
		ShutdownTimeout:      2 * time.Second,
		ForceShutdownTimeout: 1 * time.Second,
	}

	err := RunWithShutdown(ctx, run, shutdown, cfg, logger)

	if err != runErr {
		t.Errorf("expected error %v, got %v", runErr, err)
	}
}

func TestRunWithShutdown_RunPanics(t *testing.T) {
	logger := &MockLogger{}

	run := func(ctx context.Context) error {
		panic("something went wrong")
	}

	shutdownCalled := false
	shutdown := func(ctx context.Context) error {
		shutdownCalled = true
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := Config{
		RunTimeout:           5 * time.Second,
		ShutdownTimeout:      2 * time.Second,
		ForceShutdownTimeout: 1 * time.Second,
	}

	err := RunWithShutdown(ctx, run, shutdown, cfg, logger)

	if err == nil {
		t.Error("expected error from panic, got nil")
	}

	if !contains(logger.ErrorCalls, "Run finished with error") {
		t.Errorf("expected 'Run finished with error' in error logs, got %v", logger.ErrorCalls)
	}

	if !shutdownCalled {
		t.Error("expected shutdown to be called even after panic")
	}

	// Проверяем, что ошибка содержит информацию о панике
	errMsg := err.Error()
	if !strings.Contains(errMsg, "run panicked") {
		t.Errorf("expected 'run panicked' in error message, got %q", errMsg)
	}
}

func TestRunWithShutdown_SignalReceived_RunFinishesGracefully(t *testing.T) {
	logger := &MockLogger{}

	runStarted := make(chan struct{})
	run := func(ctx context.Context) error {
		close(runStarted)
		<-ctx.Done()
		return ctx.Err()
	}

	shutdownCalled := false
	shutdown := func(ctx context.Context) error {
		shutdownCalled = true
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())

	cfg := Config{
		RunTimeout:           5 * time.Second,
		ShutdownTimeout:      2 * time.Second,
		ForceShutdownTimeout: 1 * time.Second,
	}

	done := make(chan error)
	go func() {
		done <- RunWithShutdown(ctx, run, shutdown, cfg, logger)
	}()

	// Ждём, пока run запустится
	<-runStarted

	// Отправляем сигнал отмены
	cancel()

	// Ждём завершения
	err := <-done

	if err != context.Canceled {
		t.Errorf("expected context.Canceled, got %v", err)
	}

	if !shutdownCalled {
		t.Error("expected shutdown to be called")
	}

	if !contains(logger.InfoCalls, "Signal received, waiting for Run to finish gracefully...") {
		t.Errorf("expected signal received message, got %v", logger.InfoCalls)
	}
}

func TestRunWithShutdown_SignalReceived_RunTimesOut(t *testing.T) {
	logger := &MockLogger{}

	runStarted := make(chan struct{})
	run := func(ctx context.Context) error {
		close(runStarted)
		// Игнорируем контекст и никогда не завершаемся
		select {}
	}

	shutdownCalled := false
	shutdown := func(ctx context.Context) error {
		shutdownCalled = true
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())

	cfg := Config{
		RunTimeout:           100 * time.Millisecond,
		ShutdownTimeout:      50 * time.Millisecond,
		ForceShutdownTimeout: 50 * time.Millisecond,
	}

	done := make(chan error)
	go func() {
		done <- RunWithShutdown(ctx, run, shutdown, cfg, logger)
	}()

	// Ждём, пока run запустится
	<-runStarted

	// Отправляем сигнал отмены
	cancel()

	// Ждём завершения
	err := <-done

	if err == nil {
		t.Error("expected timeout error, got nil")
	}

	if !contains(logger.ErrorCalls, "Run did not finish within timeout, forcing shutdown") {
		t.Errorf("expected timeout message, got %v", logger.ErrorCalls)
	}

	if !shutdownCalled {
		t.Error("expected shutdown to be called even on timeout")
	}
}

func TestRunWithShutdown_ShutdownError(t *testing.T) {
	logger := &MockLogger{}

	run := func(ctx context.Context) error {
		return nil
	}

	shutdownErr := errors.New("shutdown failed")
	shutdown := func(ctx context.Context) error {
		return shutdownErr
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := Config{
		RunTimeout:           5 * time.Second,
		ShutdownTimeout:      2 * time.Second,
		ForceShutdownTimeout: 1 * time.Second,
	}

	err := RunWithShutdown(ctx, run, shutdown, cfg, logger)

	// run завершился успешно, но shutdown вернул ошибку
	// Теперь RunWithShutdown должна вернуть ошибку shutdown
	if err != shutdownErr {
		t.Errorf("expected shutdown error %v, got %v", shutdownErr, err)
	}

	if !contains(logger.ErrorCalls, "Shutdown error") {
		t.Errorf("expected 'Shutdown error' in logs, got %v", logger.ErrorCalls)
	}
}

func TestRunWithShutdown_BothErrors_RunPriority(t *testing.T) {
	logger := &MockLogger{}

	runErr := errors.New("run failed")
	run := func(ctx context.Context) error {
		return runErr
	}

	shutdownErr := errors.New("shutdown failed")
	shutdown := func(ctx context.Context) error {
		return shutdownErr
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := Config{
		RunTimeout:           5 * time.Second,
		ShutdownTimeout:      2 * time.Second,
		ForceShutdownTimeout: 1 * time.Second,
	}

	err := RunWithShutdown(ctx, run, shutdown, cfg, logger)

	// Ошибка run имеет приоритет
	if err != runErr {
		t.Errorf("expected run error %v to have priority, got %v", runErr, err)
	}

	// Но ошибка shutdown всё равно логируется
	if !contains(logger.ErrorCalls, "Shutdown error") {
		t.Errorf("expected 'Shutdown error' to be logged, got %v", logger.ErrorCalls)
	}
}

func TestRunWithShutdown_ForceShutdownTimeout(t *testing.T) {
	logger := &MockLogger{}

	runStarted := make(chan struct{})
	run := func(ctx context.Context) error {
		close(runStarted)
		// Игнорируем контекст и никогда не завершаемся
		select {}
	}

	shutdown := func(ctx context.Context) error {
		// Проверяем, что у контекста есть таймаут
		_, ok := ctx.Deadline()
		if !ok {
			t.Error("expected context with deadline in force shutdown")
		}
		<-ctx.Done()
		return ctx.Err()
	}

	ctx, cancel := context.WithCancel(context.Background())

	cfg := Config{
		RunTimeout:           50 * time.Millisecond,
		ShutdownTimeout:      20 * time.Millisecond,
		ForceShutdownTimeout: 30 * time.Millisecond,
	}

	done := make(chan error)
	go func() {
		done <- RunWithShutdown(ctx, run, shutdown, cfg, logger)
	}()

	// Ждём, пока run запустится
	<-runStarted

	// Отправляем сигнал отмены
	cancel()

	// Ждём завершения
	err := <-done

	if err == nil {
		t.Error("expected timeout error")
	}

	if !contains(logger.ErrorCalls, "Run did not finish within timeout, forcing shutdown") {
		t.Errorf("expected force shutdown error message, got %v", logger.ErrorCalls)
	}

	// Проверяем, что в ошибке упоминается именно graceful shutdown timeout
	errMsg := err.Error()
	if !strings.Contains(errMsg, "graceful shutdown timed out") {
		t.Errorf("expected 'graceful shutdown timed out' in error message, got %q", errMsg)
	}
}

func TestRunWithShutdown_RunFinishesBeforeSignal(t *testing.T) {
	logger := &MockLogger{}

	runStarted := make(chan struct{})
	runFinished := make(chan struct{})

	run := func(ctx context.Context) error {
		close(runStarted)
		// Выполняем работу, а затем завершаемся сами, без сигнала
		time.Sleep(50 * time.Millisecond)
		close(runFinished)
		return nil
	}

	shutdownCalled := false
	shutdown := func(ctx context.Context) error {
		shutdownCalled = true
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := Config{
		RunTimeout:           5 * time.Second,
		ShutdownTimeout:      2 * time.Second,
		ForceShutdownTimeout: 1 * time.Second,
	}

	done := make(chan error)
	go func() {
		done <- RunWithShutdown(ctx, run, shutdown, cfg, logger)
	}()

	// Ждём завершения run без отправки сигнала
	<-runFinished

	// Ждём завершения RunWithShutdown
	err := <-done

	if err != nil {
		t.Errorf("expected no error, got %v", err)
	}

	if !shutdownCalled {
		t.Error("expected shutdown to be called")
	}

	if !contains(logger.InfoCalls, "Run finished normally") {
		t.Errorf("expected 'Run finished normally' in logs, got %v", logger.InfoCalls)
	}
}

func TestRunWithShutdown_ContextDeadlineRespected(t *testing.T) {
	logger := &MockLogger{}

	runStarted := make(chan struct{})
	run := func(ctx context.Context) error {
		close(runStarted)
		<-ctx.Done()
		return ctx.Err()
	}

	shutdown := func(ctx context.Context) error {
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())

	cfg := Config{
		RunTimeout:           5 * time.Second,
		ShutdownTimeout:      2 * time.Second,
		ForceShutdownTimeout: 1 * time.Second,
	}

	done := make(chan error)
	go func() {
		done <- RunWithShutdown(ctx, run, shutdown, cfg, logger)
	}()

	// Ждём, пока run запустится
	<-runStarted

	// Отправляем сигнал отмены
	cancel()

	err := <-done

	if err != context.Canceled {
		t.Errorf("expected context.Canceled, got %v", err)
	}
}

// Helper функция для проверки наличия строки в слайсе
func contains(slice []string, s string) bool {
	for _, v := range slice {
		if v == s {
			return true
		}
	}
	return false
}

// Benchmark для проверки производительности
func BenchmarkRunWithShutdown(b *testing.B) {
	logger := &MockLogger{}

	run := func(ctx context.Context) error {
		return nil
	}

	shutdown := func(ctx context.Context) error {
		return nil
	}

	cfg := Config{
		RunTimeout:           5 * time.Second,
		ShutdownTimeout:      2 * time.Second,
		ForceShutdownTimeout: 1 * time.Second,
	}

	for i := 0; i < b.N; i++ {
		ctx, cancel := context.WithCancel(context.Background())
		RunWithShutdown(ctx, run, shutdown, cfg, logger)
		cancel()
	}
}
