package config

import (
	"os"
	"testing"
)

var keys = []string{
	"APP_ENV", "APP_PORT",
	"POSTGRESQL_HOST", "POSTGRESQL_USERNAME", "POSTGRESQL_PASSWORD", "POSTGRESQL_DBNAME", "POSTGRESQL_PORT",
	"BASE_URL_BDG", "BASE_URL_NODE", "JETPHOTOS_URL",
}

func unsetAll(t *testing.T) {
	for _, key := range keys {
		t.Setenv(key, "") // restores the value after the test
		os.Unsetenv(key)
	}
}

func TestFromEnvDefaults(t *testing.T) {
	unsetAll(t)

	want := Config{
		Mode:     "debug",
		Port:     "8080",
		Database: DatabaseConfig{Host: "localhost", User: "postgres", Password: "", Name: "air_trail_db", Port: "5432"},
	}

	if got := FromEnv(); got != want {
		t.Errorf("FromEnv() = %+v, want %+v", got, want)
	}
}

func TestFromEnvValues(t *testing.T) {
	unsetAll(t)
	values := map[string]string{
		"APP_ENV": "release", "APP_PORT": "9000",
		"POSTGRESQL_HOST": "db", "POSTGRESQL_USERNAME": "u", "POSTGRESQL_PASSWORD": "p", "POSTGRESQL_DBNAME": "n", "POSTGRESQL_PORT": "1",
		"BASE_URL_BDG": "http://bdg/api", "BASE_URL_NODE": "http://node", "JETPHOTOS_URL": "http://photos",
	}
	for key, value := range values {
		t.Setenv(key, value)
	}

	want := Config{
		Mode:     "release",
		Port:     "9000",
		Database: DatabaseConfig{Host: "db", User: "u", Password: "p", Name: "n", Port: "1"},
		Upstream: UpstreamConfig{BaseURLBDG: "http://bdg/api", BaseURLNode: "http://node", JetPhotosURL: "http://photos"},
	}

	if got := FromEnv(); got != want {
		t.Errorf("FromEnv() = %+v, want %+v", got, want)
	}
}

func TestDSN(t *testing.T) {
	got := DatabaseConfig{Host: "h", User: "u", Password: "p", Name: "n", Port: "1"}.DSN()
	want := "host=h user=u password=p dbname=n port=1 sslmode=disable TimeZone=Asia/Jakarta"

	if got != want {
		t.Errorf("DSN() = %q, want %q", got, want)
	}
}
