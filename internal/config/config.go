// Package config загружает конфигурацию приложения из переменных
// окружения и, по возможности, из файла .env в корне проекта.
package config

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
)

// Config хранит значения настроек приложения.
type Config struct {
	// DSN — строка подключения к PostgreSQL.
	DSN string
	// Host — адрес, на котором запускается HTTP-сервер.
	// Сайт использует 0.0.0.0 (доступ со всех интерфейсов),
	// desktop-приложение — 127.0.0.1 (только локальная машина).
	Host string
	// Port — порт HTTP-сервера.
	Port string
	// SessionSecret — секрет, защищающий токены сессий.
	SessionSecret string
}

// DefaultDSN — подключение к локальному PostgreSQL из docker-compose.yml.
const DefaultDSN = "postgres://promtok:promtok@localhost:5432/promtok?sslmode=disable"

// DefaultHost — по умолчанию сайт доступен со всех сетевых интерфейсов.
const DefaultHost = "0.0.0.0"

// DesktopHost — для desktop-приложения сервер доступен только локально.
const DesktopHost = "127.0.0.1"

// Load читает конфигурацию из окружения, предварительно загрузив файл .env.
func Load(envFile string) (*Config, error) {
	if envFile == "" {
		envFile = ".env"
	}
	// Файл .env опционален: если его нет, используем переменные окружения.
	if err := loadEnvFile(envFile); err != nil {
		return nil, fmt.Errorf("загрузка файла конфигурации %s: %w", envFile, err)
	}

	cfg := &Config{
		DSN:            getenv("PROMTOK_DSN", DefaultDSN),
		Host:           getenv("PROMTOK_HOST", DefaultHost),
		Port:           getenv("PROMTOK_PORT", "8080"),
		SessionSecret:  os.Getenv("PROMTOK_SESSION_SECRET"),
	}

	// Секрет сессий должен быть стабильным между перезапусками,
	// поэтому при отсутствии генерируем случайный и сообщаем о нём.
	if cfg.SessionSecret == "" {
		secret, err := randomSecret()
		if err != nil {
			return nil, fmt.Errorf("генерация секрета сессий: %w", err)
		}
		cfg.SessionSecret = secret
	}
	return cfg, nil
}

// loadEnvFile заполняет переменные окружения из файла в формате key=value.
// Уже существующие переменные окружения не перекрываются.
func loadEnvFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		// Нет файла .env — это нормально, вернёмся к окружению.
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, value)
		}
	}
	return scanner.Err()
}

// getenv возвращает значение переменной окружения или значение по умолчанию.
func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// randomSecret генерирует случайный ключ сессий из 32 байт.
func randomSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
