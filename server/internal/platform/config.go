package platform

import (
	"os"
	"strings"
)

// Config controls all Cloud Relay Station planes (all-in-one, gateway, edge-hub, control, worker).
type Config struct {
	Role                string
	HTTPAddr            string
	DatabaseURL         string
	RedisAddr           string
	PluginHostURL       string
	PluginHostToken     string
	MasterKey           string
	AdminBootstrapToken string
	AllowedOrigins      []string
}

func LoadConfig(defaultRole string) Config {
	origins := strings.Split(envOr("MTSEC_ALLOWED_ORIGINS", "*"), ",")
	for i := range origins {
		origins[i] = strings.TrimSpace(origins[i])
	}
	return Config{
		Role:                envOr("MTSEC_ROLE", defaultRole),
		HTTPAddr:            envOr("MTSEC_HTTP_ADDR", ":8080"),
		DatabaseURL:         os.Getenv("MTSEC_DATABASE_URL"),
		RedisAddr:           os.Getenv("MTSEC_REDIS_ADDR"),
		PluginHostURL:       envOr("MTSEC_PLUGIN_HOST_URL", "http://127.0.0.1:9090"),
		PluginHostToken:     envOr("MTSEC_PLUGIN_HOST_TOKEN", "dev-plugin-host-secret"),
		MasterKey:           envOr("MTSEC_MASTER_KEY", "mtsec-dev-master-key-change-in-production"),
		AdminBootstrapToken: envOr("MTSEC_ADMIN_BOOTSTRAP_TOKEN", "mtsec-admin-dev-token"),
		AllowedOrigins:      origins,
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
