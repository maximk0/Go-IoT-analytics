package config

import (
	"os"
	"strconv"
)

type Config struct {
	Port          string
	RedisAddr     string
	RedisPassword string
	Workers       int
	QueueSize     int
	CacheTTL      int
}

func getEnv(key, fallback string) string {
	value := os.Getenv(key)

	if value == "" {
		return fallback
	}

	return value
}

func getEnvInt(key string, fallback int) int {
	value := os.Getenv(key)

	if value == "" {
		return fallback
	}

	number, err := strconv.Atoi(value)

	if err != nil || number <= 0 {
		return fallback
	}

	return number
}

func Load() Config {
	return Config{
		Port:          getEnv("PORT", "8080"),
		RedisAddr:     getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword: os.Getenv("REDIS_PASSWORD"),
		Workers:       getEnvInt("WORKERS", 4),
		QueueSize:     getEnvInt("QUEUE_SIZE", 4096),
		CacheTTL:      getEnvInt("CACHE_TTL", 300),
	}
}
