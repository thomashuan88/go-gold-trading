package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	DSN        string
	Schedule   string
	Timezone   string
	RunOnStart bool
	Once       bool
	WebPort    string
}

func Load(once bool) (Config, error) {
	cfg := Config{
		Schedule:   envOr("SCHEDULE", "30 8 * * *"),
		Timezone:   envOr("TIMEZONE", "Asia/Kuala_Lumpur"),
		RunOnStart: envBool("RUN_ON_START", true),
		Once:       once,
		WebPort:    envOr("WEB_PORT", "8011"),
	}

	if raw := strings.TrimSpace(os.Getenv("DATABASE_URL")); raw != "" {
		cfg.DSN = raw
		return cfg, nil
	}

	host := envOr("DB_HOST", "127.0.0.1")
	port := envOr("DB_PORT", "5432")
	user := envOr("DB_USER", "postgres")
	password := os.Getenv("DB_PASSWORD")
	name := envOr("DB_NAME", "gold_trading")
	sslmode := envOr("DB_SSLMODE", "disable")

	if password == "" {
		return cfg, fmt.Errorf("DB_PASSWORD is required (or set DATABASE_URL)")
	}

	u := &url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(user, password),
		Host:     host + ":" + port,
		Path:     "/" + name,
		RawQuery: url.Values{"sslmode": {sslmode}}.Encode(),
	}
	cfg.DSN = u.String()
	return cfg, nil
}

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envBool(key string, def bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}
