// Package store содержит доступы к базе данных PostgreSQL:
// миграции схемы, запросы к каталогу, заказам и пользователям,
// а также наполнение БД начальными данными (seed).
package store

import (
	"context"
	_ "embed"
	"database/sql"
	"errors"
	"fmt"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // регистрация драйвера "pgx" для database/sql

	"promtok/internal/domain"
)

//go:embed schema.sql
var schemaSQL string

// Store — структура доступа к базе данных.
type Store struct {
	db *sql.DB
}

// Open открывает соединение с PostgreSQL по строке DSN.
func Open(ctx context.Context, dsn string) (*Store, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("открытие базы данных: %w", err)
	}
	// Проверим доступ к базе сразу при открытии. Повторяем несколько раз:
	// сервер может ещё завершать загрузку (FATAL 57P03 — database system
	// is starting up), и подключение в этот момент ещё не готово.
	var pingErr error
	for attempt := 0; attempt < 5; attempt++ {
		pingErr = db.PingContext(ctx)
		if pingErr == nil {
			return &Store{db: db}, nil
		}
		time.Sleep(time.Duration(attempt+1) * 300 * time.Millisecond)
	}
	_ = db.Close()
	return nil, fmt.Errorf("проверка подключения к базе: %w", pingErr)
}

// Close закрывает соединение с базой данных.
func (s *Store) Close() error {
	return s.db.Close()
}

// Migrate применяет схему базы данных (создание таблиц и индексов).
func (s *Store) Migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, schemaSQL); err != nil {
		return fmt.Errorf("применение схемы базы данных: %w", err)
	}
	return nil
}

// GetUserByLogin загружает пользователя по логину (без пароля, по ТЗ).
func (s *Store) GetUserByLogin(ctx context.Context, login string) (*domain.User, error) {
	var u domain.User
	err := s.db.QueryRowContext(ctx,
		`SELECT id, login, first_name, last_name, middle_name, role
		   FROM users WHERE login = $1`, login).
		Scan(&u.ID, &u.Login, &u.FirstName, &u.LastName, &u.MiddleName, &u.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("поиск пользователя по логину %q: %w", login, err)
	}
	return &u, nil
}
