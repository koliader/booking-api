package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLoadEnvReadsEveryKey(t *testing.T) {
	t.Setenv("ENVIRONMENT", "docker")
	t.Setenv("DB_SOURCE", "postgresql://u:p@db:5432/booking")
	t.Setenv("TOKEN_KEY", "dev-only-signing-key-change-me-0123456789")
	t.Setenv("ACCESS_TOKEN_DURATION", "12h")
	t.Setenv("ADMIN_LOGIN", "admin")
	t.Setenv("ADMIN_PASSWORD_HASH", "hash")
	t.Setenv("SERVER_ADDRESS", "0.0.0.0:8080")
	t.Setenv("SALON_TIMEZONE", "Europe/Sofia")
	t.Setenv("OPENS_AT", "09:00")
	t.Setenv("CLOSES_AT", "19:00")
	unsetWebhook(t)

	cfg, err := Load(t.TempDir())
	require.NoError(t, err)
	require.Equal(t, "postgresql://u:p@db:5432/booking", cfg.DBSource)
	require.Equal(t, "0.0.0.0:8080", cfg.ServerAddress)
}

func TestLoadEnvReportsMissingKeys(t *testing.T) {
	t.Setenv("ENVIRONMENT", "docker")
	t.Setenv("DB_SOURCE", "")
	t.Setenv("TOKEN_KEY", "dev-only-signing-key-change-me-0123456789")
	t.Setenv("ACCESS_TOKEN_DURATION", "12h")
	t.Setenv("ADMIN_LOGIN", "admin")
	t.Setenv("ADMIN_PASSWORD_HASH", "hash")
	t.Setenv("SERVER_ADDRESS", "")
	t.Setenv("SALON_TIMEZONE", "Europe/Sofia")
	t.Setenv("OPENS_AT", "09:00")
	t.Setenv("CLOSES_AT", "19:00")

	_, err := Load(t.TempDir())
	require.EqualError(t, err, "missing required config: DB_SOURCE, SERVER_ADDRESS")
}

func TestLoadFileKeepsQuotedHashAndParsesDuration(t *testing.T) {
	t.Setenv("ENVIRONMENT", "")
	unsetWebhook(t)
	dir := t.TempDir()
	const hash = `$argon2id$v=19$m=65536,t=1,p=8$c2FsdA$aGFzaA`
	env := "DB_SOURCE=postgresql://u:p@localhost:5432/booking\n" +
		"SERVER_ADDRESS=127.0.0.1:8090\nENVIRONMENT=dev\n" +
		"SALON_TIMEZONE=Europe/Sofia\nOPENS_AT=09:00\nCLOSES_AT=19:00\n" +
		"TOKEN_KEY=dev-only-signing-key-change-me-0123456789\nACCESS_TOKEN_DURATION=12h\n" +
		"ADMIN_LOGIN=admin\nADMIN_PASSWORD_HASH='" + hash + "'\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "app.env"), []byte(env), 0o600))

	cfg, err := Load(dir)
	require.NoError(t, err)
	require.Equal(t, hash, cfg.AdminPasswordHash, "the $ in the hash are not expanded")
	require.Equal(t, 12*time.Hour, cfg.AccessTokenDuration)
}

// unsetWebhook keeps a webhook set in the developer's shell out of a test.
func unsetWebhook(t *testing.T) {
	t.Helper()
	t.Setenv("WEBHOOK_URL", "")
	t.Setenv("WEBHOOK_SECRET", "")
}

// setRequired sets every required variable, for tests about the others.
func setRequired(t *testing.T) {
	t.Helper()
	for key, value := range map[string]string{
		"ENVIRONMENT":           "docker",
		"DB_SOURCE":             "postgresql://u:p@db:5432/booking",
		"TOKEN_KEY":             "dev-only-signing-key-change-me-0123456789",
		"ACCESS_TOKEN_DURATION": "12h",
		"ADMIN_LOGIN":           "admin",
		"ADMIN_PASSWORD_HASH":   "hash",
		"SERVER_ADDRESS":        "0.0.0.0:8080",
		"SALON_TIMEZONE":        "Europe/Sofia",
		"OPENS_AT":              "09:00",
		"CLOSES_AT":             "19:00",
	} {
		t.Setenv(key, value)
	}
}

func TestWebhookConfig(t *testing.T) {
	const (
		url    = "https://n8n.example.com/webhook/bookings"
		secret = "0123456789abcdef0123456789abcdef" // 32 characters
	)
	tests := map[string]struct {
		url, secret string
		err         string
	}{
		"both empty: off":   {},
		"both set: on":      {url: url, secret: secret},
		"http is allowed":   {url: "http://127.0.0.1:5678/webhook/bookings", secret: secret},
		"only the url":      {url: url, err: "WEBHOOK_URL is set but WEBHOOK_SECRET is not"},
		"only the secret":   {secret: secret, err: "WEBHOOK_SECRET is set but WEBHOOK_URL is not"},
		"short secret":      {url: url, secret: secret[1:], err: "WEBHOOK_SECRET must be at least 32 characters"},
		"relative url":      {url: "/webhook/bookings", secret: secret, err: "WEBHOOK_URL must be"},
		"no scheme":         {url: "n8n.example.com/webhook", secret: secret, err: "WEBHOOK_URL must be"},
		"host without //":   {url: "localhost:5678/webhook", secret: secret, err: "WEBHOOK_URL must be"},
		"other scheme":      {url: "ftp://n8n.example.com/webhook", secret: secret, err: "WEBHOOK_URL must be"},
		"no host":           {url: "https:///webhook", secret: secret, err: "WEBHOOK_URL must be"},
		"port without host": {url: "http://:5678/webhook", secret: secret, err: "WEBHOOK_URL must be"},
		"not a url":         {url: "http://host:port/%zz", secret: secret, err: "WEBHOOK_URL must be"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			setRequired(t)
			t.Setenv("WEBHOOK_URL", tt.url)
			t.Setenv("WEBHOOK_SECRET", tt.secret)

			cfg, err := Load(t.TempDir())
			if tt.err == "" {
				require.NoError(t, err)
				require.Equal(t, tt.url != "", cfg.WebhookEnabled())
				require.Equal(t, tt.url, cfg.WebhookURL)
				require.Equal(t, tt.secret, cfg.WebhookSecret)
				return
			}
			require.ErrorContains(t, err, tt.err)
			if tt.secret != "" {
				require.NotContains(t, err.Error(), tt.secret)
			}
		})
	}
}

// app.env written before the webhook existed has neither variable: setting
// them in the environment must still turn it on.
func TestLoadFileReadsOptionalKeysFromEnvironment(t *testing.T) {
	setRequired(t)
	t.Setenv("ENVIRONMENT", "")
	t.Setenv("WEBHOOK_URL", "http://127.0.0.1:5678/webhook/bookings")
	t.Setenv("WEBHOOK_SECRET", "0123456789abcdef0123456789abcdef")
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "app.env"), []byte("ENVIRONMENT=dev\n"), 0o600))

	cfg, err := Load(dir)
	require.NoError(t, err)
	require.True(t, cfg.WebhookEnabled())
}
