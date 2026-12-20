package postgres

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/plugin/opentelemetry/tracing"
)

// Option configures the GORM PostgreSQL connection.
type Option func(*config)

type config struct {
	maxOpenConns    int
	maxIdleConns    int
	connMaxLifetime time.Duration
	connMaxIdleTime time.Duration
	logLevel        logger.LogLevel
	enableTracing   bool
}

// WithMaxOpenConns sets the maximum number of open connections to the database.
func WithMaxOpenConns(n int) Option {
	return func(c *config) {
		if n > 0 {
			c.maxOpenConns = n
		}
	}
}

// WithMaxIdleConns sets the maximum number of idle connections in the pool.
func WithMaxIdleConns(n int) Option {
	return func(c *config) {
		if n > 0 {
			c.maxIdleConns = n
		}
	}
}

// WithConnMaxLifetime sets the maximum lifetime of a connection.
func WithConnMaxLifetime(d time.Duration) Option {
	return func(c *config) {
		if d > 0 {
			c.connMaxLifetime = d
		}
	}
}

// WithConnMaxIdleTime sets the maximum idle time of a connection.
func WithConnMaxIdleTime(d time.Duration) Option {
	return func(c *config) {
		if d > 0 {
			c.connMaxIdleTime = d
		}
	}
}

// WithLogLevel sets the GORM SQL logger level.
func WithLogLevel(level logger.LogLevel) Option {
	return func(c *config) {
		c.logLevel = level
	}
}

// WithOTelTracing enables or disables the OpenTelemetry GORM plugin.
func WithOTelTracing(enabled bool) Option {
	return func(c *config) {
		c.enableTracing = enabled
	}
}

// SanitizeDSNForPgBouncer strips Prisma-only query parameters (pgbouncer, schema)
// that PostgreSQL wire protocol rejects, and detects whether the connection targets PgBouncer.
func SanitizeDSNForPgBouncer(rawURL string) (dsn string, usesPgBouncer bool, err error) {
	if strings.TrimSpace(rawURL) == "" {
		return "", false, fmt.Errorf("database url is empty")
	}

	u, err := url.Parse(rawURL)
	if err != nil {
		return "", false, fmt.Errorf("parsing database url: %w", err)
	}

	q := u.Query()
	usesPgBouncer = strings.EqualFold(q.Get("pgbouncer"), "true") ||
		u.Port() == "6432" ||
		strings.Contains(strings.ToLower(u.Hostname()), "pgbouncer")

	q.Del("pgbouncer")
	q.Del("schema")
	u.RawQuery = q.Encode()

	return u.String(), usesPgBouncer, nil
}

// NewGormDB opens a GORM v2 PostgreSQL connection configured with PgBouncer transaction-mode
// best practices (PreferSimpleProtocol: true, PrepareStmt: false, SkipDefaultTransaction: true)
// and bounded connection pool settings.
func NewGormDB(ctx context.Context, databaseURL string, opts ...Option) (*gorm.DB, error) {
	cfg := config{
		maxOpenConns:    15,
		maxIdleConns:    5,
		connMaxLifetime: 5 * time.Minute,
		connMaxIdleTime: 1 * time.Minute,
		logLevel:        logger.Warn,
		enableTracing:   true,
	}
	for _, opt := range opts {
		opt(&cfg)
	}

	dsn, usesPgBouncer, err := SanitizeDSNForPgBouncer(databaseURL)
	if err != nil {
		return nil, err
	}

	db, err := gorm.Open(postgres.New(postgres.Config{
		DSN:                  dsn,
		PreferSimpleProtocol: usesPgBouncer,
	}), &gorm.Config{
		PrepareStmt:            !usesPgBouncer,
		SkipDefaultTransaction: true,
		Logger:                 logger.Default.LogMode(cfg.logLevel),
	})
	if err != nil {
		return nil, fmt.Errorf("opening gorm postgres connection: %w", err)
	}

	if cfg.enableTracing {
		if err := db.Use(tracing.NewPlugin(tracing.WithoutMetrics())); err != nil {
			return nil, fmt.Errorf("registering otelgorm plugin: %w", err)
		}
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("getting underlying sql.DB: %w", err)
	}

	sqlDB.SetMaxOpenConns(cfg.maxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.maxIdleConns)
	sqlDB.SetConnMaxLifetime(cfg.connMaxLifetime)
	sqlDB.SetConnMaxIdleTime(cfg.connMaxIdleTime)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := sqlDB.PingContext(pingCtx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("pinging postgres database: %w", err)
	}

	return db, nil
}
