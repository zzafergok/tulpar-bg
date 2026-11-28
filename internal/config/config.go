// Package config loads and validates runtime environment configuration.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/caarlos0/env/v11"
)

// Config holds all validated runtime settings parsed from environment variables.
type Config struct {
	Env      string     `env:"APP_ENV" envDefault:"local"`
	LogLevel slog.Level `env:"LOG_LEVEL" envDefault:"info"`
	HTTP     HTTP
	DB       DB
	Redis    Redis
	JWT      JWT
	Argon2   Argon2
	SMTP     SMTP
	S3       S3
	OTEL     OTEL
}

// HTTP configures public API and internal admin listeners.
type HTTP struct {
	Addr            string        `env:"HTTP_ADDR" envDefault:":8080"`
	AdminAddr       string        `env:"ADMIN_ADDR" envDefault:":9090"`
	PprofEnabled    bool          `env:"PPROF_ENABLED" envDefault:"false"`
	ReadTimeout     time.Duration `env:"HTTP_READ_TIMEOUT" envDefault:"15s"`
	WriteTimeout    time.Duration `env:"HTTP_WRITE_TIMEOUT" envDefault:"30s"`
	ShutdownTimeout time.Duration `env:"HTTP_SHUTDOWN_TIMEOUT" envDefault:"20s"`
	CORSOrigins     []string      `env:"CORS_ORIGINS" envDefault:"*" envSeparator:","`
	MaxBodyBytes    int64         `env:"HTTP_MAX_BODY_BYTES" envDefault:"1048576"`
}

// DB configures PostgreSQL connection pooling and statement limits.
type DB struct {
	URL              string        `env:"DB_URL,required"`
	MaxConns         int32         `env:"DB_MAX_CONNS" envDefault:"20"`
	MinConns         int32         `env:"DB_MIN_CONNS" envDefault:"2"`
	ConnMaxLifetime  time.Duration `env:"DB_CONN_MAX_LIFETIME" envDefault:"30m"`
	ConnMaxIdleTime  time.Duration `env:"DB_CONN_MAX_IDLE" envDefault:"5m"`
	StatementTimeout time.Duration `env:"DB_STATEMENT_TIMEOUT" envDefault:"10s"`
	AutoMigrate      bool          `env:"AUTO_MIGRATE" envDefault:"false"`
}

// Redis configures Redis connection URL for cache and distributed rate limits.
type Redis struct {
	URL string `env:"REDIS_URL" envDefault:"redis://127.0.0.1:6379/0"`
}

// JWT configures signing secrets, issuer, and token TTLs.
type JWT struct {
	AccessSecret  string        `env:"JWT_ACCESS_SECRET,required,unset"`
	RefreshSecret string        `env:"JWT_REFRESH_SECRET,required,unset"`
	AccessTTL     time.Duration `env:"JWT_ACCESS_TTL" envDefault:"15m"`
	RefreshTTL    time.Duration `env:"JWT_REFRESH_TTL" envDefault:"720h"`
	Issuer        string        `env:"JWT_ISSUER" envDefault:"tulpar-bg"`
}

// Argon2 configures password hashing memory, iteration, and parallelism costs.
type Argon2 struct {
	MemoryKB    uint32 `env:"ARGON2_MEMORY_KB" envDefault:"65536"`
	Iterations  uint32 `env:"ARGON2_ITERATIONS" envDefault:"2"`
	Parallelism uint8  `env:"ARGON2_PARALLELISM" envDefault:"1"`
}

// SMTP configures transactional email relay delivery.
type SMTP struct {
	Host    string `env:"SMTP_HOST" envDefault:"127.0.0.1"`
	Port    int    `env:"SMTP_PORT" envDefault:"1025"`
	From    string `env:"SMTP_FROM" envDefault:"no-reply@tulpar.dev"`
	Enabled bool   `env:"SMTP_ENABLED" envDefault:"false"`
}

// S3 configures S3-compatible object storage presigning.
type S3 struct {
	Endpoint      string `env:"S3_ENDPOINT" envDefault:"http://127.0.0.1:9000"`
	Region        string `env:"S3_REGION" envDefault:"us-east-1"`
	Bucket        string `env:"S3_BUCKET" envDefault:"tulpar-bg"`
	AccessKey     string `env:"S3_ACCESS_KEY" envDefault:"minioadmin"`
	SecretKey     string `env:"S3_SECRET_KEY" envDefault:"minioadmin"`
	PublicBaseURL string `env:"S3_PUBLIC_BASE_URL" envDefault:"http://127.0.0.1:9000/tulpar-bg"`
}

// OTEL configures OpenTelemetry collector export metadata.
type OTEL struct {
	Endpoint    string `env:"OTEL_ENDPOINT"`
	ServiceName string `env:"OTEL_SERVICE_NAME" envDefault:"tulpar-bg"`
}

// Load parses Config from environment variables and runs Validate.
func Load() (Config, error) {
	cfg, err := env.ParseAs[Config]()
	if err != nil {
		return Config{}, fmt.Errorf("parse config env: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate enforces security invariants on parsed Config fields.
func (c Config) Validate() error {
	if len(c.JWT.AccessSecret) < 32 {
		return errors.New("JWT_ACCESS_SECRET must be at least 32 characters")
	}
	if len(c.JWT.RefreshSecret) < 32 {
		return errors.New("JWT_REFRESH_SECRET must be at least 32 characters")
	}
	if c.Env == "production" && c.DB.AutoMigrate {
		return errors.New("AUTO_MIGRATE must be false in production")
	}
	return nil
}
