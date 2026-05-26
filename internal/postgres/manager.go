package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "github.com/lib/pq"
)

type Manager struct {
	db *sql.DB
}

type Config struct {
	Host     string
	Port     int
	User     string
	Password string
	Database string
}

func NewManager(cfg Config) (*Manager, error) {
	dsn := fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=disable",
		cfg.Host, cfg.Port, cfg.User, cfg.Password, cfg.Database,
	)
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to postgres: %w", err)
	}
	db.SetMaxOpenConns(5)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(5 * time.Minute)

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping postgres: %w", err)
	}

	return &Manager{db: db}, nil
}

func (m *Manager) CreateDatabase(ctx context.Context, name string) error {
	_, err := m.db.ExecContext(ctx, fmt.Sprintf("CREATE DATABASE %s", quoteIdent(name)))
	return err
}

func (m *Manager) CreateUser(ctx context.Context, username, password string) error {
	_, err := m.db.ExecContext(ctx, fmt.Sprintf(
		"CREATE USER %s WITH PASSWORD '%s'",
		quoteIdent(username), password,
	))
	return err
}

func (m *Manager) GrantPrivileges(ctx context.Context, database, username string) error {
	_, err := m.db.ExecContext(ctx, fmt.Sprintf(
		"GRANT ALL PRIVILEGES ON DATABASE %s TO %s",
		quoteIdent(database), quoteIdent(username),
	))
	return err
}

func (m *Manager) IsHealthy(ctx context.Context) bool {
	return m.db.PingContext(ctx) == nil
}

func (m *Manager) Close() error {
	return m.db.Close()
}

func quoteIdent(name string) string {
	return fmt.Sprintf(`"%s"`, name)
}
