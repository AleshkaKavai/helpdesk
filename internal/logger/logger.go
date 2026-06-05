package logger

import (
	"fmt"
	"io"
	"path/filepath"
	"runtime/debug"

	"github.com/alexeidkl/helpdesk/internal/config"

	"log/slog"
	"os"

	"gopkg.in/natefinch/lumberjack.v2"
)

// injectable writer for configuration warnings (helps testing without global stderr replacement)
var configWarnWriter io.Writer = os.Stderr

// CloseableLogger is a wrapper around slog.Logger that also holds an optional closer.
// The closer (for example a file-rotation writer) may hold OS resources that must be released.
// Callers MUST call Close() when the logger is no longer needed (for example: defer l.Close())
// to ensure buffers are flushed and file handles are closed; otherwise logs may be lost.
type CloseableLogger struct {
	*slog.Logger
	closer io.Closer
}

func (c *CloseableLogger) Info(msg string, keysAndValues ...interface{}) {
	if c != nil && c.Logger != nil {
		c.Logger.Info(msg, keysAndValues...)
	}
}

func (c *CloseableLogger) Debug(msg string, keysAndValues ...interface{}) {
	if c != nil && c.Logger != nil {
		c.Logger.Debug(msg, keysAndValues...)
	}
}

func (c *CloseableLogger) Warn(msg string, keysAndValues ...interface{}) {
	if c != nil && c.Logger != nil {
		c.Logger.Warn(msg, appendStackIfNeeded(keysAndValues...)...)
	}
}

func (c *CloseableLogger) WarnStack(msg string, keysAndValues ...interface{}) {
	if c != nil && c.Logger != nil {
		c.Logger.Warn(msg, append(keysAndValues, "stack", string(debug.Stack()))...)
	}
}

func (c *CloseableLogger) Error(msg string, keysAndValues ...interface{}) {
	if c != nil && c.Logger != nil {
		c.Logger.Error(msg, appendStackIfNeeded(keysAndValues...)...)
	}
}

func (c *CloseableLogger) ErrorStack(msg string, keysAndValues ...interface{}) {
	if c != nil && c.Logger != nil {
		c.Logger.Error(msg, append(keysAndValues, "stack", string(debug.Stack()))...)
	}
}

func (c *CloseableLogger) Console(msg string, keysAndValues ...interface{}) {
	fmt.Fprintf(configWarnWriter, "%s: ", msg)
}

func appendStackIfNeeded(keysAndValues ...interface{}) []interface{} {
	if len(keysAndValues)%2 != 0 {
		return keysAndValues
	}

	for i := 0; i < len(keysAndValues); i += 2 {
		key, ok := keysAndValues[i].(string)
		if !ok {
			continue
		}
		if key == "error" || key == "err" || key == "panic" {
			return append(keysAndValues, "stack", string(debug.Stack()))
		}
	}

	return keysAndValues
}

// Close closes the underlying closer if present and returns any error from it.
func (c *CloseableLogger) Close() error {
	if c.closer != nil {
		return c.closer.Close()
	}
	return nil
}

func InitLogger(logConfig config.LogConfig) (*CloseableLogger, error) {
	// Определяем тип вывода
	wr, wc, err := parseOutputType(logConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to parse output type: %w", err)
	}

	// Определяем уровень логирования
	level := parseLogLevel(logConfig.Level)

	// Определяем обработчик логирования
	handler, err := parseLogType(logConfig.LogType, wr, level)
	if err != nil {
		return nil, fmt.Errorf("failed to parse log type: %w", err)
	}

	fmt.Fprintf(configWarnWriter, "Logger initialized with type %q, output %q, level %q\n",
		logConfig.LogType, logConfig.LogOutput, logConfig.Level)

	return &CloseableLogger{
		Logger: slog.New(handler),
		closer: wc,
	}, nil
}

func parseLogType(logType string, wr io.Writer, level slog.Level) (slog.Handler, error) {
	switch logType {
	case "json":
		return slog.NewJSONHandler(wr, &slog.HandlerOptions{
			Level: level,
		}), nil
	case "text":
		return slog.NewTextHandler(wr, &slog.HandlerOptions{
			Level: level,
		}), nil
	default:
		return nil, fmt.Errorf("unknown log type %q, fallback to text", logType)
	}
}

func parseOutputType(logConfig config.LogConfig) (io.Writer, io.Closer, error) {

	// Validate rotation parameters for file output: must be >= 0
	if logConfig.LogOutput == "file" {
		if logConfig.MaxSize < 0 || logConfig.MaxBackups < 0 || logConfig.MaxAge < 0 {
			return nil, nil, fmt.Errorf("rotation parameters must be >= 0 (MaxSize=%d, MaxBackups=%d, MaxAge=%d)",
				logConfig.MaxSize, logConfig.MaxBackups, logConfig.MaxAge)
		}
	}

	var wr io.Writer
	var wc io.Closer
	switch logConfig.LogOutput {
	case "file":
		path, err := getPath(logConfig.Path)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to get path: %w", err)
		}

		lj := &lumberjack.Logger{
			Filename:   path,
			MaxSize:    logConfig.MaxSize, // MB
			MaxBackups: logConfig.MaxBackups,
			MaxAge:     logConfig.MaxAge, // days
			Compress:   logConfig.Compress,
		}

		wr = lj
		wc = lj
	case "stdout":
		wr = os.Stdout
	default:
		return nil, nil, fmt.Errorf("unknown log output %q, fallback to stdout", logConfig.LogOutput)
	}
	return wr, wc, nil
}

func parseLogLevel(level string) slog.Level {
	switch level {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func getPath(configPath string) (string, error) {
	// Если путь задан явно и строгий режим — проверяем абсолютность
	if configPath != "" {
		if !filepath.IsAbs(configPath) {
			wd, err := os.Getwd()
			if err != nil {
				return "", fmt.Errorf("failed to get current working directory: %w", err)
			}
			configPath = filepath.Join(wd, configPath)
		}
		// создаём директорию
		if err := os.MkdirAll(filepath.Dir(configPath), 0755); err != nil {
			return "", err
		}
		if ok, err := canOpenLogFile(configPath); !ok {
			return "", fmt.Errorf("failed to open log file: %w", err)
		}

		return configPath, nil
	}

	// Путь не задан — fallback на старое поведение ./apps.log
	var fallbackPath string
	if wd, err := os.Getwd(); err == nil {
		fallbackPath = filepath.Join(wd, "apps.log")
	} else {
		return "", fmt.Errorf("failed to get current working directory: %w", err)
	}

	// Ensure directory exists before creating the file.
	if err := os.MkdirAll(filepath.Dir(fallbackPath), 0755); err != nil {
		return "", fmt.Errorf("failed to create log directory for fallback path: %w", err)
	}

	if ok, err := canOpenLogFile(fallbackPath); !ok {
		return "", fmt.Errorf("failed to open fallback log file: %w", err)
	}

	fmt.Fprintf(configWarnWriter, "WARNING: log path not specified, using fallback %s. "+
		"Please set absolute path in config to avoid issues.\n", fallbackPath)

	return fallbackPath, nil
}

func canOpenLogFile(path string) (bool, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0644)
	if err != nil {
		return false, fmt.Errorf("failed to open log file: %w", err)
	}
	_ = f.Close()
	return true, nil
}
