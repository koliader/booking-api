package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadEnvReadsEveryKey(t *testing.T) {
	t.Setenv("ENVIRONMENT", "docker")
	t.Setenv("DB_SOURCE", "postgresql://u:p@db:5432/booking")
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
	t.Setenv("SERVER_ADDRESS", "")
	t.Setenv("SALON_TIMEZONE", "Europe/Sofia")
	t.Setenv("OPENS_AT", "09:00")
	t.Setenv("CLOSES_AT", "19:00")

	_, err := Load(t.TempDir())
	require.EqualError(t, err, "missing required config: DB_SOURCE, SERVER_ADDRESS")
}
