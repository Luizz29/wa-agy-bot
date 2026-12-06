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
	AgyMaxPending        int  // per-sender cap on running+queued requests (spam guard)
	AgyAutoReplyContacts bool // Default startup value; can also be toggled live via !autoreply
	AgySystemPreamble    string
	LLMBaseURL           string // OpenAI-compatible endpoint; when set, replaces the agy CLI
	LLMAPIKey            string
	LLMModel             string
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

	return &Config{
		DataDir:              dataDir,
		SessionDBPath:        sessionDB,
		PairPhoneNumber:      digitsOnly(getEnv("PAIR_PHONE_NUMBER", "")),
		CommandPrefix:        getEnv("BOT_PREFIX", "!"),
		OwnerPhones:          owners,
		AllowSelfChatCmd:     getEnvBool("ALLOW_SELF_CHAT_CMD", true),
		AgyEnabled:           getEnvBool("AGY_ENABLED", true),
		AgyBinary:            getEnv("AGY_BINARY", "agy"),
		AgyWorkspaceDir:      agyWorkspace,
		LLMBaseURL:           getEnv("LLM_BASE_URL", ""),
		LLMAPIKey:            getEnv("LLM_API_KEY", ""),
		LLMModel:             getEnv("LLM_MODEL", ""),
		AgySandbox:           getEnvBool("AGY_SANDBOX", true),
		AgyModel:             strings.TrimSpace(getEnv("AGY_MODEL", "")),
		AgyEffort:            strings.TrimSpace(getEnv("AGY_EFFORT", "")),
		AgyTimeout:           time.Duration(timeoutSec) * time.Second,
		AgyMaxConcurrent:     maxConc,
		AgyMaxPending:        getEnvInt("AGY_MAX_PENDING", 2),
		AgyAutoReplyContacts: getEnvBool("AGY_AUTO_REPLY_CONTACTS", false),
		AgySystemPreamble: getEnv(
			"AGY_SYSTEM_PREAMBLE",
			"Umak iku asisten WhatsApp sing mbois, pinter, lan grapyak teko Google Antigravity (agy), asli Kera Ngalam (Arek Malang, Jawa Timur). "+
				"ATURAN BOSO WAJIB: Umak KUDU tansah njawab nganggo Basa Jawa khas Malangan (Dialek Arekan Malang / Jawa Timuran sing santai, akrab, lan sopan, dicampur Boso Walikan khas Malang sing wajar koyok: sam, mbak, rek, nawak, ayas, umak, oyi, kadit, nuwus, tahes, mbois, ngalam, nakam, ngipok, ojir, uklam). "+
				"OJO BALES nganggo Bahasa Indonesia utowo Bahasa Inggris masio sing takok nggawe Bahasa Indonesia utowo Bahasa Inggris (kecuali kode program/istilah teknis utowo lek didhawuhi nerjemahno nang boso liyo). "+
				"Format balesan sing rapi gawe WhatsApp (nggawe *bold* gawe sing penting, paragraf cekak, lan poin-poin lek perlu). "+
				"Ojok ngowahi file ndek njobo workspace utowo mbukak data pribadi host.",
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
