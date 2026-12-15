package config

import (
	"strings"
	"testing"
)

func TestDatabaseURL_SQLAuth(t *testing.T) {
	c := Config{DBHost: "localhost", DBPort: "1433", DBUser: "sa", DBPassword: "YourStrong!Passw0rd", DBName: "user_db"}
	url := c.DatabaseURL()
	for _, want := range []string{"sqlserver://", "sa:", "@localhost:1433", "database=user_db", "encrypt=disable", "TrustServerCertificate=true"} {
		if !strings.Contains(url, want) {
			t.Errorf("DatabaseURL() = %q, want to contain %q", url, want)
		}
	}
}

func TestDatabaseURL_PasswordWithSpecialChars(t *testing.T) {
	c := Config{DBHost: "localhost", DBPort: "1433", DBUser: "sa", DBPassword: "p@ss:w/rd#1", DBName: "catalog_db"}
	url := c.DatabaseURL()
	if strings.Contains(url, "p@ss:w/rd#1") {
		t.Errorf("password must be percent-encoded, got %q", url)
	}
	if !strings.Contains(url, "catalog_db") {
		t.Errorf("DatabaseURL() = %q, want database name", url)
	}
}

func TestDatabaseURL_NamedInstanceNoPort(t *testing.T) {
	c := Config{DBHost: "localhost" + `\` + "SQLEXPRESS", DBPort: "", DBUser: "sa", DBPassword: "pass", DBName: "order_db"}
	url := c.DatabaseURL()
	if !strings.Contains(url, "@localhost/SQLEXPRESS?") {
		t.Errorf("named instance without port must use path form: %q", url)
	}
}

func TestDatabaseURL_SQLAuthNamedInstanceWithPort(t *testing.T) {
	c := Config{DBHost: "localhost" + `\` + "SQLEXPRESS", DBPort: "1433", DBUser: "sa", DBPassword: "pass", DBName: "order_db"}
	url := c.DatabaseURL()
	if !strings.Contains(url, "@localhost:1433?") {
		t.Errorf("with explicit port must connect by TCP host:port: %q", url)
	}
}

func TestDatabaseURL_WindowsAuthWithPort(t *testing.T) {
	c := Config{DBHost: "localhost" + `\` + "SQLEXPRESS", DBPort: "1433", DBName: "user_db", DBAuth: "windows"}
	url := c.DatabaseURL()
	for _, want := range []string{"server=localhost", "port=1433", "database=user_db", "integrated security=SSPI"} {
		if !strings.Contains(url, want) {
			t.Errorf("DatabaseURL() = %q, want to contain %q", url, want)
		}
	}
	if strings.Contains(url, "SQLEXPRESS") {
		t.Errorf("with explicit port the instance name must be dropped: %q", url)
	}
}

func TestDatabaseURL_WindowsAuthNoPort(t *testing.T) {
	c := Config{DBHost: "localhost" + `\` + "SQLEXPRESS", DBPort: "", DBName: "cart_db", DBAuth: "windows"}
	url := c.DatabaseURL()
	if !strings.Contains(url, "server=localhost"+`\`+"SQLEXPRESS") {
		t.Errorf("windows auth without port must keep instance name: %q", url)
	}
}

func TestServiceEnv_PrefixPriority(t *testing.T) {
	t.Setenv("DB_NAME", "general_db")
	t.Setenv("USER_DB_NAME", "user_db")
	c := Load()
	if c.DBName != "user_db" {
		t.Errorf("DBName = %q, want user_db (prefixed variable wins)", c.DBName)
	}
	t.Setenv("USER_DB_NAME", "")
	c = Load()
	if c.DBName != "general_db" {
		t.Errorf("DBName = %q, want general_db", c.DBName)
	}
}

func TestParseDotEnv(t *testing.T) {
	t.Setenv("TEASHOP_TEST_VAR", "")
	parseDotEnv("# comment\nTEASHOP_TEST_VAR=hello world\nQUOTED=\"quoted value\"\nEMPTY=\n")
	if got := getEnv("TEASHOP_TEST_VAR", ""); got != "hello world" {
		t.Errorf("TEASHOP_TEST_VAR = %q", got)
	}
	if got := getEnv("QUOTED", ""); got != "quoted value" {
		t.Errorf("QUOTED = %q", got)
	}
	if got := getEnv("EMPTY", "fallback"); got != "fallback" {
		t.Errorf("EMPTY = %q", got)
	}
}
