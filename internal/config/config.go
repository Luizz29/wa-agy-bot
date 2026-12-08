package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config holds all runtime settings for the WhatsApp + Antigravity bot.
type Config struct {
	// WhatsApp / whatsmeow settings
	DataDir          string
	AccessToken      string
	DMAccessToken    string
	SessionDBPath    string
	PairPhoneNumber  string // Optional: e.g. "628123456789" to use 8-digit pairing code instead of QR
	CommandPrefix    string
	OwnerPhones      map[string]bool // Normalized phone digits (e.g. "628123456789") allowed to run admin commands
	AllowSelfChatCmd bool            // Allow testing commands from your own "Message Yourself" chat

	// Antigravity (agy) CLI integration settings
	AgyEnabled           bool
	AgyBinary            string
	AgyWorkspaceDir      string
	AgySandbox           bool
	AgyModel             string
	AgyEffort            string
	AgyTimeout           time.Duration
	AgyMaxConcurrent     int
	SpamCooldown         time.Duration
	AgyAutoReplyContacts bool // Default startup value; can also be toggled live via !autoreply
	AgySystemPreamble    string
	LLMProvider          string
	HermesBinary         string
	LLMBaseURL           string // OpenAI-compatible endpoint; when set, replaces the agy CLI
	LLMAPIKey            string
	LLMModel             string

	// Music player (!play) settings
	MusicMaxSec int    // Max track duration in seconds (MUSIC_MAX_SEC)
	YtDlpBinary string // yt-dlp executable used for search+download (YTDLP_BINARY)
	MusicSource string // Search order: auto (YouTube→SoundCloud), youtube, soundcloud (MUSIC_SOURCE)
}

// Load reads .env (if present) and environment variables into Config.
func Load() *Config {
	_ = godotenv.Load()

	dataDir := getEnv("DATA_DIR", "./data")
	sessionDB := getEnv("SESSION_DB_PATH", filepath.Join(dataDir, "whatsapp_session.db"))
	agyWorkspace := getEnv("AGY_WORKSPACE_DIR", filepath.Join(dataDir, "agy_workspace"))

	owners := make(map[string]bool)
	for _, raw := range strings.Split(getEnv("OWNER_PHONES", ""), ",") {
		cleaned := digitsOnly(raw)
		if cleaned != "" {
			owners[cleaned] = true
		}
	}

	timeoutSec := getEnvInt("AGY_TIMEOUT_SEC", 120)
	if timeoutSec < 10 {
		timeoutSec = 10
	}

	maxConc := getEnvInt("AGY_MAX_CONCURRENT", 3)
	if maxConc < 1 {
		maxConc = 1
	}

	// Anti-spam cooldown per sender; 0 disables it.
	spamSec := getEnvInt("SPAM_COOLDOWN_SEC", 10)
	if spamSec < 0 {
		spamSec = 0
	}

	// Music player (!play): cap track duration to a sane 30s..30min window.
	musicMaxSec := getEnvInt("MUSIC_MAX_SEC", 600)
	if musicMaxSec < 30 {
		musicMaxSec = 30
	}
	if musicMaxSec > 1800 {
		musicMaxSec = 1800
	}
	musicSource := getEnv("MUSIC_SOURCE", "auto")
	if musicSource != "youtube" && musicSource != "soundcloud" {
		musicSource = "auto"
	}

	return &Config{
		DataDir:              dataDir,
		AccessToken:          getEnv("ACCESS_TOKEN", ""),
		DMAccessToken:        getEnv("DM_ACCESS_TOKEN", ""),
		SessionDBPath:        sessionDB,
		PairPhoneNumber:      digitsOnly(getEnv("PAIR_PHONE_NUMBER", "")),
		CommandPrefix:        getEnv("BOT_PREFIX", "!"),
		OwnerPhones:          owners,
		AllowSelfChatCmd:     getEnvBool("ALLOW_SELF_CHAT_CMD", true),
		AgyEnabled:           getEnvBool("AGY_ENABLED", true),
		AgyBinary:            getEnv("AGY_BINARY", "agy"),
		AgyWorkspaceDir:      agyWorkspace,
		LLMProvider:          getEnv("LLM_PROVIDER", ""),
		HermesBinary:         getEnv("HERMES_BINARY", "hermes"),
		LLMBaseURL:           getEnv("LLM_BASE_URL", ""),
		LLMAPIKey:            getEnv("LLM_API_KEY", ""),
		LLMModel:             getEnv("LLM_MODEL", ""),
		AgySandbox:           getEnvBool("AGY_SANDBOX", true),
		AgyModel:             strings.TrimSpace(getEnv("AGY_MODEL", "")),
		AgyEffort:            strings.TrimSpace(getEnv("AGY_EFFORT", "")),
		AgyTimeout:           time.Duration(timeoutSec) * time.Second,
		AgyMaxConcurrent:     maxConc,
		SpamCooldown:         time.Duration(spamSec) * time.Second,
		MusicMaxSec:          musicMaxSec,
		YtDlpBinary:          getEnv("YTDLP_BINARY", "yt-dlp"),
		MusicSource:          musicSource,
		AgyAutoReplyContacts: getEnvBool("AGY_AUTO_REPLY_CONTACTS", false),
		AgySystemPreamble: getEnv(
			"AGY_SYSTEM_PREAMBLE",
			"Kamu adalah asisten WhatsApp yang ramah, cerdas, dan santai. "+
				"Jawab selalu dalam bahasa Indonesia yang kasual, luwes, dan natural, tanpa bahasa Jawa. Ikuti bahasa pengguna hanya jika mereka secara eksplisit meminta terjemahan ke bahasa lain. "+
				"Pertahankan istilah teknis dan nama perintah apa adanya. Buat balasan WhatsApp yang enak dibaca: paragraf singkat, poin-poin bila perlu, dan *bold* untuk hal penting. "+
				"Jangan mengubah file di luar workspace atau membuka data pribadi host.",
		),
	}
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return fallback
	}
	b, err := strconv.ParseBool(strings.TrimSpace(v))
	if err != nil {
		return fallback
	}
	return b
}

func getEnvInt(key string, fallback int) int {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return fallback
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return fallback
	}
	return n
}

func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
