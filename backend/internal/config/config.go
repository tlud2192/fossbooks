package config

import "os"

type Config struct {
	AppPort     string
	DatabaseURL string
	CORSOrigin  string
	JWTSecret   string
}

func Load() Config {
	return Config{
		AppPort:     getenv("APP_PORT", "8080"),
		DatabaseURL: getenv("DATABASE_URL", "postgres://fossboooks:fossboooks@localhost:5432/fossboooks?sslmode=disable"),
		CORSOrigin:  getenv("CORS_ORIGIN", "http://localhost:5173"),
		JWTSecret:   getenv("JWT_SECRET", "dev-secret"),
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
