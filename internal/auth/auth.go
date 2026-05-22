package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/alexeidkl/helpdesk/internal/logger"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

// LoadConfigFromFile читает client credentials JSON и возвращает oauth2.Config
func LoadConfigFromFile(ctx context.Context, credentialsPath string, scope ...string) (*oauth2.Config, error) {
	b, err := os.ReadFile(credentialsPath)
	if err != nil {
		// Пытаемся получить текущую директорию для улучшения сообщения об ошибке
		var fullPath string
		if cwd, errCwd := os.Getwd(); errCwd == nil {
			fullPath = filepath.Join(cwd, credentialsPath)
		} else {
			// Если не можем получить cwd, используем просто имя файла
			fullPath = credentialsPath
		}
		return nil, fmt.Errorf("read config from file %s: %w", fullPath, err)
	}
	config, err := google.ConfigFromJSON(b, scope...)
	if err != nil {
		return nil, fmt.Errorf("parse credentials: %w", err)
	}
	return config, nil
}

// TokenFromFile читает токен из файла
func TokenFromFile(path string) (*oauth2.Token, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	tok := &oauth2.Token{}
	if err := json.NewDecoder(f).Decode(tok); err != nil {
		return nil, err
	}
	return tok, nil
}

// SaveToken сохраняет токен в файл (создаёт папку при необходимости)
func SaveToken(log *logger.CloseableLogger, path string, token *oauth2.Token) error {
	log.Info("Saving token to %s\n", path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create token dir: %w", err)
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return fmt.Errorf("open token file: %w", err)
	}
	defer f.Close()
	if err := json.NewEncoder(f).Encode(token); err != nil {
		return fmt.Errorf("encode token: %w", err)
	}
	return nil
}

type AuthCodeReader func(prompt string) (string, error)

// defaultAuthCodeReader - интерактивное чтение кода из stdin
func defaultAuthCodeReader(prompt string) (string, error) {
	var code string
	fmt.Println(prompt)
	if _, err := fmt.Scan(&code); err != nil {
		return "", err
	}
	return code, nil
}

// GetClient получает HTTP клиент, используя token file или интерактивный flow.
// Это тонкая обёртка над LoadTokenSource для обратной совместимости.
func GetClient(ctx context.Context, log *logger.CloseableLogger, config *oauth2.Config, tokenFile string, authCodeReader AuthCodeReader) (*http.Client, error) {
	tokenSource, err := LoadTokenSource(ctx, log, config, tokenFile, authCodeReader, false, "")
	if err != nil {
		return nil, err
	}
	return oauth2.NewClient(ctx, tokenSource), nil
}

// IsNotExist helper
func IsNotExist(err error) bool {
	if err == nil {
		return false
	}
	if pe, ok := err.(*os.PathError); ok {
		return os.IsNotExist(pe.Err)
	}
	return os.IsNotExist(err)
}

// getTokenEmail получает email аккаунта из токена через Google API
func getTokenEmail(ctx context.Context, config *oauth2.Config, tok *oauth2.Token) (string, error) {
	// Создаём HTTP клиент с этим токеном
	client := config.Client(ctx, tok)

	// Запрашиваем информацию о пользователе
	resp, err := client.Get("https://www.googleapis.com/oauth2/v1/userinfo?alt=json")
	if err != nil {
		return "", fmt.Errorf("failed to fetch user info: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	var userInfo struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&userInfo); err != nil {
		return "", fmt.Errorf("failed to decode user info: %w", err)
	}

	return userInfo.Email, nil
}

// WarnFunc - функция для логирования предупреждений (может быть переопределена)
type WarnFunc func(format string, args ...interface{})

// LoadTokenSource - это рекомендуемая точка входа.
// Она загружает токен из файла, при необходимости запускает полный flow,
// и возвращает TokenSource, который автоматически обновляет и сохраняет токены.
//
// Параметры:
//   - forceReauthenticate: если true, игнорирует сохранённый токен и требует новую авторизацию
//   - expectedEmail: если указан, проверяет совпадение с email аккаунта в токене
//   - authCodeReader: если nil, будет использован defaultAuthCodeReader (интерактивный stdin)
func LoadTokenSource(ctx context.Context, log *logger.CloseableLogger, config *oauth2.Config, tokenFile string, authCodeReader AuthCodeReader, forceReauthenticate bool, expectedEmail string) (oauth2.TokenSource, error) {
	// Используем logger как WarnFunc
	warnFunc := func(format string, args ...interface{}) {
		if log != nil {
			log.Warn(format, args...)
		}
	}

	return LoadTokenSourceWithWarn(ctx, log, config, tokenFile, authCodeReader, forceReauthenticate, expectedEmail, warnFunc)
}

// LoadTokenSourceWithWarn - расширенная версия LoadTokenSource с возможностью кастомного обработчика предупреждений.
// Используется внутри и может быть полезна для тестирования.
func LoadTokenSourceWithWarn(ctx context.Context, log *logger.CloseableLogger, config *oauth2.Config, tokenFile string, authCodeReader AuthCodeReader, forceReauthenticate bool, expectedEmail string, warn WarnFunc) (oauth2.TokenSource, error) {
	// Если authCodeReader не передан, используем stdin по умолчанию
	if authCodeReader == nil {
		authCodeReader = defaultAuthCodeReader
	}

	// Если warn не передан, используем no-op
	if warn == nil {
		warn = func(format string, args ...interface{}) {}
	}

	var tok *oauth2.Token
	var err error

	// 1. Пытаемся прочитать токен из файла (если не требуется пересборка)
	if !forceReauthenticate {
		tok, err = TokenFromFile(tokenFile)
	} else {
		// Явно говорим что файла нет, чтобы принудить переавторизацию
		err = os.ErrNotExist
		if log != nil {
			log.Info("Force reauthenticate flag is set, requesting new authorization")
		}
	}

	// 2. Если файла нет, запускаем полный OAuth2 flow для получения первого токена
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("unexpected error reading token file: %w", err)
		}

		// Получаем код и обмениваем его на токен
		authURL := config.AuthCodeURL("state-token", oauth2.AccessTypeOffline)
		code, err := authCodeReader(fmt.Sprintf("Go to the following link then type the authorization code:\n%v", authURL))
		if err != nil {
			return nil, fmt.Errorf("read auth code: %w", err)
		}
		tok, err = config.Exchange(ctx, code)
		if err != nil {
			return nil, fmt.Errorf("exchange token: %w", err)
		}

		// Сохраняем первый, только что полученный токен
		if err := SaveToken(log, tokenFile, tok); err != nil {
			// Не фатально, если не сохранился, но мы предупредим
			warn("cannot save initial token: %v", err)
		}
	}

	// 3. Проверяем совпадение email если указан expectedEmail
	if expectedEmail != "" {
		email, err := getTokenEmail(ctx, config, tok)
		if err != nil {
			warn("could not get email from token: %v, will request new authorization", err)
			// Удаляем старый токен и запускаем новую авторизацию
			if err := os.Remove(tokenFile); err != nil {
				warn("could not remove token file: %v", err)
			}

			// Запускаем flow для получения нового токена
			authURL := config.AuthCodeURL("state-token", oauth2.AccessTypeOffline)
			code, err := authCodeReader(fmt.Sprintf("Email mismatch. Go to the following link then type the authorization code:\n%v", authURL))
			if err != nil {
				return nil, fmt.Errorf("read auth code: %w", err)
			}
			tok, err = config.Exchange(ctx, code)
			if err != nil {
				return nil, fmt.Errorf("exchange token: %w", err)
			}

			if err := SaveToken(log, tokenFile, tok); err != nil {
				warn("cannot save token after email verification failure: %v", err)
			}
		} else if email != expectedEmail {
			if log != nil {
				log.Info("Expected email %s but got %s, requesting new authorization", expectedEmail, email)
			}
			// Удаляем старый токен и запускаем новую авторизацию
			if err := os.Remove(tokenFile); err != nil {
				warn("could not remove token file: %v", err)
			}

			// Запускаем flow для получения нового токена
			authURL := config.AuthCodeURL("state-token", oauth2.AccessTypeOffline)
			code, err := authCodeReader(fmt.Sprintf("Go to the following link then type the authorization code:\n%v", authURL))
			if err != nil {
				return nil, fmt.Errorf("read auth code: %w", err)
			}
			tok, err = config.Exchange(ctx, code)
			if err != nil {
				return nil, fmt.Errorf("exchange token: %w", err)
			}

			if err := SaveToken(log, tokenFile, tok); err != nil {
				warn("cannot save token after email mismatch: %v", err)
			}
		} else {
			if log != nil {
				log.Info("Email verified: %s", email)
			}
		}
	}

	// 4. Создаем TokenSource и оборачиваем его в сохранитель токенов.
	base := config.TokenSource(ctx, tok)
	src := oauth2.ReuseTokenSource(tok, base)
	return &saveTokenSource{src: src, file: tokenFile, last: tok, log: log}, nil
}

// saveTokenSource реализует oauth2.TokenSource и автоматически сохраняет токен при обновлении.
type saveTokenSource struct {
	src  oauth2.TokenSource
	file string
	mu   sync.Mutex
	last *oauth2.Token
	log  *logger.CloseableLogger
}

func (s *saveTokenSource) Token() (*oauth2.Token, error) {
	t, err := s.src.Token()
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	changed := s.last == nil ||
		s.last.AccessToken != t.AccessToken ||
		s.last.RefreshToken != t.RefreshToken ||
		!s.last.Expiry.Equal(t.Expiry)

	if changed {
		if err := SaveToken(s.log, s.file, t); err != nil {
			if s.log != nil {
				s.log.Debug("warning: auto-save refreshed token failed: %v\n", err)
			}
		} else {
			// store a copy to avoid races if caller mutates the token
			c := *t
			s.last = &c
		}
	}
	return t, nil
}
