// Package config reads settings from environment variables. Every variable
// has a default or may be empty, so the app starts without a .env file.
// Keep .env.example in sync with this file.
package config

import (
	"os"
	"strconv"

	"hackos/internal/geo"
)

const (
	// defaultAddr is where the API listens; nginx proxies /api here.
	defaultAddr = ":8080"
	// defaultDBPath is the SQLite file used when running outside Docker.
	defaultDBPath = "shop.db"
	// defaultLogFile is the app's own log, relative to the folder it runs
	// in; docker-compose.yml points it at the repo's logs/ folder.
	defaultLogFile = "logs/app.log"
	// defaultLLMBaseURL is Groq's OpenAI-compatible endpoint.
	defaultLLMBaseURL = "https://api.groq.com/openai/v1"
	// defaultLLMModel supports strict JSON-schema output on Groq.
	defaultLLMModel = "openai/gpt-oss-20b"
	// defaultSarvamBaseURL is Sarvam's API, for speech-to-text and spoken replies.
	defaultSarvamBaseURL = "https://api.sarvam.ai"
	// defaultWhisperBaseURL is Groq's OpenAI-compatible audio API, the
	// speech-to-text fallback when Sarvam has no key or is busy.
	defaultWhisperBaseURL = "https://api.groq.com/openai/v1"
	// defaultWhisperModel is Groq's multilingual Whisper.
	defaultWhisperModel = "whisper-large-v3-turbo"

	// Default shop-wide daily caps on provider calls. The live link is
	// public, so these keep free credits from running out during evaluation.
	defaultLLMPerDay = 500
	defaultSTTPerDay = 400
	defaultTTSPerDay = 150
)

// Config is the full runtime configuration.
type Config struct {
	Addr    string
	DBPath  string
	LogFile string // the log is written here as well as to stdout
	GeoIP   GeoIP
	LLM     LLM
	Sarvam  Sarvam
	Whisper Whisper
	Daily   Daily
}

// LLM points at any OpenAI-compatible chat completions API.
type LLM struct {
	BaseURL string
	APIKey  string // empty means "key not set"
	Model   string
}

// Sarvam is used for speech-to-text and spoken replies.
type Sarvam struct {
	BaseURL string
	APIKey  string // empty: no Sarvam; the browser speaks replies
}

// Whisper is the speech-to-text fallback (Groq by default).
type Whisper struct {
	BaseURL string
	APIKey  string // defaults to the Groq key
	Model   string
}

// GeoIP looks up where new visitors are, for the log.
type GeoIP struct {
	URL   string // with %s for the IP; "off" turns lookups off
	Token string // optional ipinfo.io token, for higher limits
}

// Daily caps provider calls across all shops per day.
type Daily struct {
	LLM, STT, TTS int
}

// Load reads the environment.
func Load() Config {
	groqKey := os.Getenv("GROQ_API_KEY")
	return Config{
		Addr:    env("ADDR", defaultAddr),
		DBPath:  env("DB_PATH", defaultDBPath),
		LogFile: env("LOG_FILE", defaultLogFile),
		GeoIP: GeoIP{
			URL:   env("GEOIP_URL", geo.DefaultURL),
			Token: os.Getenv("GEOIP_TOKEN"),
		},
		LLM: LLM{
			BaseURL: env("LLM_BASE_URL", defaultLLMBaseURL),
			APIKey:  env("LLM_API_KEY", groqKey),
			Model:   env("LLM_MODEL", defaultLLMModel),
		},
		Sarvam: Sarvam{
			BaseURL: env("SARVAM_BASE_URL", defaultSarvamBaseURL),
			APIKey:  os.Getenv("SARVAM_API_KEY"),
		},
		Whisper: Whisper{
			BaseURL: env("WHISPER_BASE_URL", defaultWhisperBaseURL),
			APIKey:  env("WHISPER_API_KEY", env("GROQ_API_KEY", groqDefault())),
			Model:   env("WHISPER_MODEL", defaultWhisperModel),
		},
		Daily: Daily{
			LLM: envInt("DAILY_LLM_CALLS", defaultLLMPerDay),
			STT: envInt("DAILY_STT_CALLS", defaultSTTPerDay),
			TTS: envInt("DAILY_TTS_CALLS", defaultTTSPerDay),
		},
	}
}

// groqDefault reuses LLM_API_KEY for Whisper when the LLM is Groq.
func groqDefault() string {
	if env("LLM_BASE_URL", defaultLLMBaseURL) == defaultLLMBaseURL {
		return os.Getenv("LLM_API_KEY")
	}
	return ""
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// envInt reads a non-negative whole number, or returns fallback.
func envInt(key string, fallback int) int {
	n, err := strconv.Atoi(os.Getenv(key))
	if err != nil || n < 0 {
		return fallback
	}
	return n
}
