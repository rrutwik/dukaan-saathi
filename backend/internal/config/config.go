// Package config reads settings from environment variables. Every variable
// has a default or may be empty, so the app starts without a .env file.
// Keep .env.example in sync with this file.
package config

import "os"

const (
	// defaultAddr is where the API listens; nginx proxies /api here.
	defaultAddr = ":8080"
	// defaultDBPath is the SQLite file used when running outside Docker.
	defaultDBPath = "shop.db"
	// defaultLLMBaseURL is Groq's OpenAI-compatible endpoint.
	defaultLLMBaseURL = "https://api.groq.com/openai/v1"
	// defaultLLMModel supports strict JSON-schema output on Groq.
	defaultLLMModel = "openai/gpt-oss-20b"
)

// Config is the full runtime configuration.
type Config struct {
	Addr   string
	DBPath string
	LLM    LLM
}

// LLM points at any OpenAI-compatible chat completions API.
type LLM struct {
	BaseURL string
	APIKey  string // empty means "key not set"
	Model   string
}

// Load reads the environment.
func Load() Config {
	return Config{
		Addr:   env("ADDR", defaultAddr),
		DBPath: env("DB_PATH", defaultDBPath),
		LLM: LLM{
			BaseURL: env("LLM_BASE_URL", defaultLLMBaseURL),
			APIKey:  env("LLM_API_KEY", os.Getenv("GROQ_API_KEY")),
			Model:   env("LLM_MODEL", defaultLLMModel),
		},
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
