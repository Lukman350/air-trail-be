// Package config reads the settings from the environment and .env.
package config

import (
	"fmt"
	"log"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	Mode     string // Gin mode: debug, release or test
	Port     string
	Database DatabaseConfig
	Upstream UpstreamConfig
}

type DatabaseConfig struct {
	Host, User, Password, Name, Port string
}

type UpstreamConfig struct {
	BaseURLBDG   string // the track service's REST API; its stream is next to it
	BaseURLNode  string // AFTN and waypoints
	JetPhotosURL string
}

func (d DatabaseConfig) DSN() string {
	return fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=disable TimeZone=Asia/Jakarta",
		d.Host, d.User, d.Password, d.Name, d.Port)
}

// Load reads .env from the working directory, then the environment. It exits when .env is missing.
func Load() Config {
	if err := godotenv.Load(); err != nil {
		log.Fatal("Error loading .env file")
	}

	return FromEnv()
}

// FromEnv reads the environment. An unset key gets its default; a key set to "" stays empty.
func FromEnv() Config {
	return Config{
		Mode: get("APP_ENV", "debug"),
		Port: get("APP_PORT", "8080"),
		Database: DatabaseConfig{
			Host:     get("POSTGRESQL_HOST", "localhost"),
			User:     get("POSTGRESQL_USERNAME", "postgres"),
			Password: get("POSTGRESQL_PASSWORD", ""),
			Name:     get("POSTGRESQL_DBNAME", "air_trail_db"),
			Port:     get("POSTGRESQL_PORT", "5432"),
		},
		Upstream: UpstreamConfig{
			BaseURLBDG:   get("BASE_URL_BDG", ""),
			BaseURLNode:  get("BASE_URL_NODE", ""),
			JetPhotosURL: get("JETPHOTOS_URL", ""),
		},
	}
}

func get(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
