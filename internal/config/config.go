// Package config loads the service configuration.
//
// Every field is required: loading fails when one is left at its zero value,
// so a missing variable stops the service at startup instead of running with
// an empty address or key. A field that may legitimately be empty is tagged
// `config:"optional"`.
package config

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"time"

	"github.com/spf13/viper"
)

type Config struct {
	DBSource      string `mapstructure:"DB_SOURCE"`
	ServerAddress string `mapstructure:"SERVER_ADDRESS"`
	Environment   string `mapstructure:"ENVIRONMENT"`
	// The salon's opening hours, as HH:MM in SalonTimezone (an IANA name).
	SalonTimezone string `mapstructure:"SALON_TIMEZONE"`
	OpensAt       string `mapstructure:"OPENS_AT"`
	ClosesAt      string `mapstructure:"CLOSES_AT"`
	// HS256 signing key of the admin tokens, at least 32 characters.
	TokenKey            string        `mapstructure:"TOKEN_KEY"`
	AccessTokenDuration time.Duration `mapstructure:"ACCESS_TOKEN_DURATION"`
	// The one admin account: a login and the argon2id hash of its password
	// (go run ./cmd/hash-password).
	AdminLogin        string `mapstructure:"ADMIN_LOGIN"`
	AdminPasswordHash string `mapstructure:"ADMIN_PASSWORD_HASH"`
	// Comma-separated origins allowed to call the API from a browser, e.g. the
	// salon site. Empty: no cross-origin access.
	CORSOrigins string `mapstructure:"CORS_ORIGINS" config:"optional"`
	// Comma-separated IPs or CIDRs of the reverse proxies in front of the API,
	// whose X-Forwarded-For is believed. Empty: the client IP is the peer
	// address, and the header is ignored, so it cannot dodge the rate limit.
	TrustedProxies string `mapstructure:"TRUSTED_PROXIES" config:"optional"`
}

// List splits a comma-separated value, dropping blanks.
func List(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// Load reads the configuration from the environment inside a container and
// from app.env in path otherwise; environment variables override app.env.
func Load(path string) (Config, error) {
	var cfg Config
	if isContainer() {
		return cfg, loadEnv(&cfg)
	}
	return cfg, loadFile(path, &cfg)
}

func isContainer() bool {
	switch os.Getenv("ENVIRONMENT") {
	case "docker", "production":
		return true
	}
	return false
}

func loadFile(path string, cfg *Config) error {
	v := viper.New()
	v.AddConfigPath(path)
	v.SetConfigName("app")
	v.SetConfigType("env")
	v.AutomaticEnv()

	if err := v.ReadInConfig(); err != nil {
		return fmt.Errorf("read app.env: %w", err)
	}
	if err := v.Unmarshal(cfg); err != nil {
		return err
	}
	return checkRequired(cfg)
}

// loadEnv reads only the environment. viper's AutomaticEnv does not apply to
// Unmarshal for keys it has never seen, so every key is set explicitly.
func loadEnv(cfg *Config) error {
	v := viper.New()
	for _, key := range configKeys(cfg) {
		v.Set(key, os.Getenv(key))
	}
	if err := v.Unmarshal(cfg); err != nil {
		return err
	}
	return checkRequired(cfg)
}

func checkRequired(cfg *Config) error {
	val := reflect.ValueOf(cfg).Elem()
	t := val.Type()
	var missing []string
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if field.Tag.Get("config") == "optional" || !val.Field(i).IsZero() {
			continue
		}
		missing = append(missing, keyOf(field))
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing required config: %s", strings.Join(missing, ", "))
	}
	return nil
}

func configKeys(cfg *Config) []string {
	t := reflect.TypeOf(cfg).Elem()
	keys := make([]string, 0, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		keys = append(keys, keyOf(t.Field(i)))
	}
	return keys
}

func keyOf(field reflect.StructField) string {
	if tag := field.Tag.Get("mapstructure"); tag != "" {
		return tag
	}
	return field.Name
}
