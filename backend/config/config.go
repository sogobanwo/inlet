// Package config loads configuration from the environment using the same
// struct-tag style as cleanenv (env / env-default / env-required) via a
// small reflect-based loader, keeping the starter's ergonomics with zero
// dependencies.
package config

import (
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
)

type Config struct {
	App       AppConfig
	HTTP      HTTPConfig
	Postgres  PostgresConfig
	Log       LogConfig
	RateLimit RateLimitConfig
	Stellar   StellarConfig
	Email     EmailConfig
	// in Config:
	Exporter ExporterConfig
}

type AppConfig struct {
	Name    string `env:"APP_NAME"    env-default:"inlet"`
	Version string `env:"APP_VERSION" env-default:"0.1.0"`
	Env     string `env:"APP_ENV"     env-default:"development"`
}

type HTTPConfig struct {
	Port string `env:"HTTP_PORT" env-default:"8080"`
}

type PostgresConfig struct {
	Host     string `env:"POSTGRES_HOST"     env-default:"localhost"`
	Port     string `env:"POSTGRES_PORT"     env-default:"5432"`
	User     string `env:"POSTGRES_USER"     env-required:"true"`
	Password string `env:"POSTGRES_PASSWORD" env-required:"true"`
	DBName   string `env:"POSTGRES_DB"       env-required:"true"`
	SSLMode  string `env:"POSTGRES_SSLMODE"  env-default:"disable"`
}

type ExporterConfig struct {
	Port string `env:"EXPORTER_PORT" env-default:"9187"`
}

// DSN renders a lib/pq connection string.
func (p PostgresConfig) DSN() string {
	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s",
		p.User, p.Password, p.Host, p.Port, p.DBName, p.SSLMode)
}

// EmailConfig is used only by the API. Without a key, emails are written to the
// log in development, and wait in the outbox anywhere else.
type EmailConfig struct {
	ResendKey    string `env:"RESEND_API_KEY"`
	From         string `env:"EMAIL_FROM"    env-default:"Inlet <no-reply@localhost>"`
	SupportEmail string `env:"SUPPORT_EMAIL"`
	// PublicURL is where people open the site, for links in emails.
	PublicURL string `env:"PUBLIC_URL" env-default:"http://localhost:3000"`
}

type LogConfig struct {
	Level string `env:"LOG_LEVEL" env-default:"info"`
}

type RateLimitConfig struct {
	PerMinute int `env:"RATE_LIMIT_PER_MIN" env-default:"100"`
}

type StellarConfig struct {
	HorizonURLs []string `env:"STELLAR_HORIZON_URLS" env-required:"true"`
	Network     string   `env:"STELLAR_NETWORK"      env-default:"testnet"`
	// StartLedger is where a brand-new database begins: a ledger number,
	// "latest", or empty for the oldest ledger Horizon has.
	StartLedger string `env:"STELLAR_START_LEDGER"`
}

// New loads configuration from the environment.
func New() (*Config, error) {
	cfg := &Config{}
	if err := load(reflect.ValueOf(cfg).Elem()); err != nil {
		return nil, err
	}
	return cfg, nil
}

// AnchorConfig is loaded only by cmd/anchorer: it holds the platform's one
// signing key, which no other service may require or read.
type AnchorConfig struct {
	SecretKey       string `env:"ANCHOR_SECRET_KEY"  env-required:"true"`
	ContractID      string `env:"ANCHOR_CONTRACT_ID" env-required:"true"`
	RPCURL          string `env:"SOROBAN_RPC_URL"    env-default:"https://soroban-testnet.stellar.org"`
	Passphrase      string `env:"STELLAR_NETWORK_PASSPHRASE" env-default:"Test SDF Network ; September 2015"`
	IntervalSeconds int    `env:"ANCHOR_INTERVAL_SECONDS" env-default:"300"`
}

func NewAnchor() (*AnchorConfig, error) {
	cfg := &AnchorConfig{}
	if err := load(reflect.ValueOf(cfg).Elem()); err != nil {
		return nil, err
	}
	if cfg.IntervalSeconds < 1 {
		return nil, fmt.Errorf("config: ANCHOR_INTERVAL_SECONDS must be at least 1")
	}
	return cfg, nil
}

func load(v reflect.Value) error {
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		f, fv := t.Field(i), v.Field(i)
		if fv.Kind() == reflect.Struct {
			if err := load(fv); err != nil {
				return err
			}
			continue
		}
		key := f.Tag.Get("env")
		if key == "" {
			continue
		}
		val, ok := os.LookupEnv(key)
		if !ok || val == "" {
			if f.Tag.Get("env-required") == "true" {
				return fmt.Errorf("config: %s is required", key)
			}
			val = f.Tag.Get("env-default")
		}
		switch fv.Kind() {
		case reflect.String:
			fv.SetString(val)
		case reflect.Int:
			n, err := strconv.Atoi(val)
			if err != nil {
				return fmt.Errorf("config: %s must be an integer: %w", key, err)
			}
			fv.SetInt(int64(n))
		case reflect.Slice:
			if fv.Type().Elem().Kind() == reflect.String {
				rawElements := strings.Split(val, ",")
				var elements []string
				for _, el := range rawElements {
					trimmed := strings.TrimSpace(el)
					if trimmed != "" {
						elements = append(elements, trimmed)
					}
				}
				fv.Set(reflect.ValueOf(elements))
			} else {
				return fmt.Errorf("config: unsupported slice element kind %s for %s", fv.Type().Elem().Kind(), key)
			}
		default:
			return fmt.Errorf("config: unsupported field kind %s for %s", fv.Kind(), key)
		}
	}
	return nil
}
