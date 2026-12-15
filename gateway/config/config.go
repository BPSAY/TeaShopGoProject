package config

import (
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	AppPort           string
	UserServiceURL    string
	CatalogServiceURL string
	CartServiceURL    string
	OrderServiceURL   string
	PaymentServiceURL string
	ReviewServiceURL  string
	JWTSecret         string
}

// DefaultJWTSecret is the fallback HMAC key used when JWT_SECRET is not set.
// It matches .env.example, docker-compose.yml and the setup scripts so that the
// gateway and every service always share one key even if .env cannot be found.
const DefaultJWTSecret = "super-secret-change-me"

func Load() Config {
	loadDotEnv()
	return Config{
		AppPort:           getEnv("APP_PORT", "8080"),
		UserServiceURL:    getEnv("USER_SERVICE_URL", "http://localhost:8081"),
		CatalogServiceURL: getEnv("CATALOG_SERVICE_URL", "http://localhost:8082"),
		CartServiceURL:    getEnv("CART_SERVICE_URL", "http://localhost:8083"),
		OrderServiceURL:   getEnv("ORDER_SERVICE_URL", "http://localhost:8084"),
		PaymentServiceURL: getEnv("PAYMENT_SERVICE_URL", "http://localhost:8085"),
		ReviewServiceURL:  getEnv("REVIEW_SERVICE_URL", "http://localhost:8086"),
		JWTSecret:         getEnv("JWT_SECRET", DefaultJWTSecret),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// loadDotEnv loads .env from the working directory or any of its ancestors, and
// also from the executable directory or any of its ancestors, without overriding
// environment variables that are already set. Searching the executable directory
// matters: if the gateway (or a service) is started from an unrelated working
// directory it can still find the shared .env, so every process signs and
// verifies JWTs with the same secret (a mismatch here is a common cause of
// "invalid or expired token" errors on otherwise valid tokens).
func loadDotEnv() {
	seen := make(map[string]bool)
	for _, dir := range dotEnvSearchDirs() {
		if dir == "" || seen[dir] {
			continue
		}
		seen[dir] = true
		p := filepath.Join(dir, ".env")
		if b, err := os.ReadFile(p); err == nil {
			parseDotEnv(string(b))
			return
		}
	}
}

// dotEnvSearchDirs returns the working directory and the executable directory,
// each followed by all of their ancestors (from the leaf upwards).
func dotEnvSearchDirs() []string {
	var dirs []string
	appendChain := func(start string) {
		for d := start; ; {
			dirs = append(dirs, d)
			parent := filepath.Dir(d)
			if parent == d {
				break
			}
			d = parent
		}
	}
	if wd, err := os.Getwd(); err == nil {
		appendChain(wd)
	}
	if exe, err := os.Executable(); err == nil {
		appendChain(filepath.Dir(exe))
	}
	return dirs
}

// parseDotEnv parses KEY=VALUE, supports comments (#) and quoted values.
func parseDotEnv(content string) {
	content = strings.TrimPrefix(content, "\ufeff") // strip UTF-8 BOM if present
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		idx := strings.Index(line, "=")
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		} else if i := strings.Index(val, " #"); i >= 0 {
			val = strings.TrimSpace(val[:i])
		}
		if key == "" {
			continue
		}
		if os.Getenv(key) == "" {
			_ = os.Setenv(key, val)
		}
	}
}
