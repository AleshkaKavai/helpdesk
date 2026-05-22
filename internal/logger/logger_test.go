package logger

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/alexeidkl/helpdesk/internal/config"
)

func captureStdOut(t *testing.T, run func()) string {
	t.Helper()
	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe error: %v", err)
	}
	// ensure reader closed eventually
	defer func() { _ = r.Close() }()

	os.Stdout = w
	// ensure stdout is restored even if test panics
	defer func() { os.Stdout = orig }()

	outC := make(chan string)
	go func() {
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, r)
		outC <- buf.String()
	}()

	run()

	_ = w.Close()
	res := <-outC
	return res
}

func captureStdErr(t *testing.T, run func()) string {
	t.Helper()
	orig := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe error: %v", err)
	}
	defer func() { _ = r.Close() }()

	os.Stderr = w
	// ensure stderr is restored even if test panics
	defer func() { os.Stderr = orig }()

	// ensure config warnings are written to our pipe as well
	origWarn := configWarnWriter
	configWarnWriter = w
	defer func() { configWarnWriter = origWarn }()

	outC := make(chan string)
	go func() {
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, r)
		outC <- buf.String()
	}()

	run()

	_ = w.Close()
	res := <-outC
	return res
}

func TestInitLoggerStdout(t *testing.T) {
	cfg := config.LogConfig{
		LogOutput: "stdout",
		LogType:   "text",
		Level:     "info",
	}

	out := captureStdOut(t, func() {
		l, err := InitLogger(cfg)
		if err != nil {
			t.Fatalf("InitLogger returned error: %v", err)
		}
		if l == nil || l.Logger == nil {
			t.Fatalf("expected non-nil logger")
		}
		// closer should be nil for stdout
		if l.closer != nil {
			t.Fatalf("expected nil closer for stdout output")
		}

		l.Info("stdout test")
		if err := l.Close(); err != nil {
			t.Fatalf("close returned error: %v", err)
		}
	})

	if !bytes.Contains([]byte(out), []byte("stdout test")) {
		t.Fatalf("expected stdout to contain logged message, got: %q", out)
	}
}

func TestInitLoggerFileAbsolutePath(t *testing.T) {
	td := t.TempDir()
	path := filepath.Join(td, "test.log")

	cfg := config.LogConfig{
		LogOutput:  "file",
		Path:       path,
		LogType:    "text",
		Level:      "debug",
		MaxSize:    1,
		MaxBackups: 1,
		MaxAge:     1,
		Compress:   false,
	}

	l, err := InitLogger(cfg)
	if err != nil {
		t.Fatalf("InitLogger returned error: %v", err)
	}
	if l == nil || l.Logger == nil {
		t.Fatalf("expected non-nil logger")
	}
	if l.closer == nil {
		t.Fatalf("expected non-nil closer for file output")
	}

	l.Info("file test")
	if err := l.Close(); err != nil {
		t.Fatalf("close returned error: %v", err)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read log file: %v", err)
	}
	if !bytes.Contains(content, []byte("file test")) {
		t.Fatalf("expected log file to contain message, got: %q", string(content))
	}
}

func TestInitLoggerFileFallbackPath(t *testing.T) {
	// change working directory to temp dir to ensure fallback path is placed there
	td := t.TempDir()

	t.Chdir(td)

	cfg := config.LogConfig{
		LogOutput:  "file",
		Path:       "", // trigger fallback
		LogType:    "text",
		Level:      "info",
		MaxSize:    1,
		MaxBackups: 1,
		MaxAge:     1,
		Compress:   false,
	}

	stderr := captureStdErr(t, func() {
		l, err := InitLogger(cfg)
		if err != nil {
			t.Fatalf("InitLogger returned error: %v", err)
		}
		if l == nil || l.Logger == nil {
			t.Fatalf("expected non-nil logger")
		}
		if l.closer == nil {
			t.Fatalf("expected non-nil closer for file output")
		}

		l.Info("fallback test")
		if err := l.Close(); err != nil {
			t.Fatalf("close returned error: %v", err)
		}
	})

	if !bytes.Contains([]byte(stderr), []byte("WARNING: log path not specified")) {
		t.Fatalf("expected stderr to contain warning about fallback path, got: %q", stderr)
	}

	fallbackPath := filepath.Join(td, "apps.log")
	content, err := os.ReadFile(fallbackPath)
	if err != nil {
		t.Fatalf("failed to read fallback log file: %v", err)
	}
	if !bytes.Contains(content, []byte("fallback test")) {
		t.Fatalf("expected fallback log file to contain message, got: %q", string(content))
	}
}

// New tests for invalid parameters / types

func TestInitLoggerInvalidLogType(t *testing.T) {
	cfg := config.LogConfig{
		LogOutput: "stdout",
		LogType:   "xml", // invalid
		Level:     "info",
	}

	_, err := InitLogger(cfg)
	if err == nil {
		t.Fatalf("expected error for invalid log type, got nil")
	}
}

func TestInitLoggerInvalidLogOutput(t *testing.T) {
	cfg := config.LogConfig{
		LogOutput: "db", // invalid
		LogType:   "text",
		Level:     "info",
	}

	_, err := InitLogger(cfg)
	if err == nil {
		t.Fatalf("expected error for invalid log output, got nil")
	}
}

func TestInitLoggerInvalidRotationParams(t *testing.T) {
	td := t.TempDir()
	path := filepath.Join(td, "test.log")

	cfg := config.LogConfig{
		LogOutput:  "file",
		Path:       path,
		LogType:    "text",
		Level:      "debug",
		MaxSize:    -1, // invalid
		MaxBackups: 1,
		MaxAge:     1,
		Compress:   false,
	}

	_, err := InitLogger(cfg)
	if err == nil {
		t.Fatalf("expected error for invalid rotation params (negative MaxSize), got nil")
	}
}
