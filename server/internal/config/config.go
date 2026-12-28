package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Env           string
	Port          string
	DBPath        string
	MediaDir      string
	SeasonID      string
	AdminUser     string
	AdminPass     string
	AllowedOrigin      string
	CloudinaryURL      string
	SupabaseURL        string
	SupabaseServiceKey string
	MaxSSEClients      int
	MaxSSEPerIP   int
}

func Load() Config {
	port := envOr("RPL_PORT", "")
	if port == "" {
		port = envOr("PORT", "8080")
	}
	return Config{
		Env:           envOr("RPL_ENV", "development"),
		Port:          port,
		DBPath:        envOr("RPL_DB_PATH", "../data/rpl_2026_27.db"),
		MediaDir:      envOr("RPL_MEDIA_DIR", "../data/media"),
		SeasonID:      envOr("RPL_SEASON_ID", "rpl-2026-27"),
		AdminUser:     envOr("RPL_ADMIN_USER", "admin"),
		AdminPass:     strings.TrimSpace(os.Getenv("RPL_ADMIN_PASS")),
		AllowedOrigin:      envOr("RPL_ALLOWED_ORIGIN", ""),
		CloudinaryURL:      envOr("CLOUDINARY_URL", ""),
		SupabaseURL:        envOr("SUPABASE_URL", ""),
		SupabaseServiceKey: envOr("SUPABASE_SERVICE_ROLE_KEY", ""),
		MaxSSEClients:      envIntOr("MAX_SSE_CLIENTS", 10000),
		MaxSSEPerIP:   envIntOr("MAX_SSE_PER_IP", 150),
	}
}

func (c Config) IsDev() bool {
	return strings.EqualFold(c.Env, "development") || strings.EqualFold(c.Env, "dev")
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envIntOr(key string, fallback int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return fallback
}
