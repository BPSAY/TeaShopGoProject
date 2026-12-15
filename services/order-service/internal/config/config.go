package config

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Config is the configuration for order-service.
//
// The SQL Server connection can be configured in two ways:
//  1. As a full connection string: <PREFIX>_DB_URL or the shared DB_URL
//     (for example: sqlserver://sa:pass@localhost\\SQLEXPRESS?database=order_db&encrypt=disable&TrustServerCertificate=true).
//  2. With individual variables: DB_HOST/DB_PORT/DB_USER/DB_PASSWORD/DB_NAME (+ DB_AUTH=windows to log in
//     with a Windows account, without a login/password).
//
// Service-prefixed variables (ORDER_DB_*) take precedence over the shared DB_* ones.
type Config struct {
	AppPort           string
	DBHost            string
	DBPort            string
	DBUser            string
	DBPassword        string
	DBName            string
	DBAuth            string
	JWTSecret         string
	CartServiceURL    string
	CatalogServiceURL string
}

// EnvPrefix is the environment-variable prefix for this service.
const EnvPrefix = "ORDER"

// DefaultJWTSecret is the fallback HMAC key used when JWT_SECRET is not set.
// It matches .env.example, docker-compose.yml and the setup scripts so that the
// gateway and every service always share one key even if .env cannot be found.
const DefaultJWTSecret = "super-secret-change-me"

func Load() Config {
	loadDotEnv()
	return Config{
		AppPort:           getEnv("APP_PORT", "8084"),
		DBHost:            serviceEnv("DB_HOST", "localhost"),
		DBPort:            serviceEnv("DB_PORT", "1433"),
		DBUser:            serviceEnv("DB_USER", "sa"),
		DBPassword:        serviceEnv("DB_PASSWORD", "YourStrong!Passw0rd"),
		DBName:            serviceEnv("DB_NAME", "order_db"),
		DBAuth:            strings.ToLower(serviceEnv("DB_AUTH", "sql")),
		JWTSecret:         getEnv("JWT_SECRET", DefaultJWTSecret),
		CartServiceURL:    serviceEnv("CART_SERVICE_URL", "http://localhost:8083"),
		CatalogServiceURL: serviceEnv("CATALOG_SERVICE_URL", "http://localhost:8082"),
	}
}

// DatabaseURL returns the connection string for github.com/microsoft/go-mssqldb.
func (c Config) DatabaseURL() string {
	// 1) Full connection string (highest priority).
	if v := serviceEnv("DB_URL", ""); v != "" {
		return v
	}

	host, instance := splitInstance(c.DBHost)
	if host == "" {
		host = "localhost"
	}
	port := c.DBPort
	hasPort := port != "" && port != "0"

	// 2) Windows Authentication (SSPI) - no login or password needed.
	//    With a port set we connect over TCP (server=host;port=...), otherwise by instance name.
	if c.DBAuth == "windows" || c.DBAuth == "sspi" || c.DBAuth == "integrated" {
		srv := host
		if instance != "" && !hasPort {
			srv = host + "\\" + instance
		}
		dsn := "server=" + srv
		if hasPort {
			dsn += ";port=" + port
		}
		dsn += ";database=" + c.DBName + ";integrated security=SSPI;encrypt=disable;TrustServerCertificate=true"
		return dsn
	}

	// 3) SQL Server authentication (login/password).
	u := &url.URL{Scheme: "sqlserver", User: url.UserPassword(c.DBUser, c.DBPassword)}
	if hasPort {
		u.Host = host + ":" + port
	} else if instance != "" {
		u.Host = host
		u.Path = "/" + instance
	} else {
		u.Host = host
	}
	q := url.Values{}
	q.Set("database", c.DBName)
	q.Set("encrypt", "disable")
	q.Set("TrustServerCertificate", "true")
	u.RawQuery = q.Encode()
	return u.String()
}

// splitInstance splits "host\instance" into host and instance.
func splitInstance(h string) (string, string) {
	h = strings.TrimSpace(h)
	if i := strings.Index(h, "\\"); i >= 0 {
		return h[:i], h[i+1:]
	}
	return h, ""
}

// serviceEnv reads <PREFIX>_<key>, then the shared <key>, then the fallback.
func serviceEnv(key, fallback string) string {
	if v := os.Getenv(EnvPrefix + "_" + key); v != "" {
		return v
	}
	return getEnv(key, fallback)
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

// parseDotEnv parses KEY=VALUE, supporting comments (#) and quotes around the value.
func parseDotEnv(content string) {
	content = strings.TrimPrefix(content, "\ufeff") // strip a UTF-8 BOM if present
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
