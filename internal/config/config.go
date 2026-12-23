package config

import (
	"errors"
	"os"
	"strconv"
)

type Config struct {
	Port           int
	DatabaseURL    string
	MaxConnections int32
}

func Load() (Config, error) {
	c := Config{Port: 8080, DatabaseURL: os.Getenv("DATABASE_URL"), MaxConnections: 5}
	if c.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if value := os.Getenv("PORT"); value != "" {
		port, err := strconv.Atoi(value)
		if err != nil || port < 1 || port > 65535 {
			return Config{}, errors.New("PORT must be between 1 and 65535")
		}
		c.Port = port
	}
	if value := os.Getenv("DATABASE_MAX_CONNECTIONS"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 10 {
			return Config{}, errors.New("DATABASE_MAX_CONNECTIONS must be between 1 and 10")
		}
		c.MaxConnections = int32(n)
	}
	return c, nil
}
