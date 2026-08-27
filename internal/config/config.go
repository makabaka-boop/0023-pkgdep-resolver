package config

import (
	"os"
	"strconv"
	"time"
)

// Config holds environment-derived configuration for the service.
type Config struct {
	Port   int
	DBPath string
	// ResolutionTimeout bounds synchronous resolution and background retries.
	ResolutionTimeout time.Duration
	// RetryMaxAttempts caps background retry attempts for transient failures.
	RetryMaxAttempts int
	// RetryBackoff is the base interval between retry attempts.
	RetryBackoff time.Duration
	// SQLiteMaxConns configures the SQLite connection pool size.
	SQLiteMaxConns int
	// WorkerInterval is the poll interval of the background retry worker.
	WorkerInterval time.Duration
}

// Load reads configuration from environment variables with sensible defaults.
func Load() Config {
	return Config{
		Port:              envInt("PORT", 8080),
		DBPath:            envStr("DB_PATH", "data/app.db"),
		ResolutionTimeout: envDuration("RESOLUTION_TIMEOUT", 30*time.Second),
		RetryMaxAttempts:  envInt("RETRY_MAX_ATTEMPTS", 3),
		RetryBackoff:      envDuration("RETRY_BACKOFF", 2*time.Second),
		SQLiteMaxConns:    envInt("SQLITE_MAX_CONNS", 4),
		WorkerInterval:    envDuration("WORKER_INTERVAL", 2*time.Second),
	}
}

func envStr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func envDuration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}
