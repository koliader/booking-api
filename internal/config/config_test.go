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
