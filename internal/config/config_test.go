package config

import (
	"strings"
	"testing"
	"time"
)

func TestSpamCooldownDefaultIs10Seconds(t *testing.T) {
	cfg := Load()
	if cfg.SpamCooldown != 10*time.Second {
		t.Fatalf("default SPAM_COOLDOWN_SEC should be 10s, got %v", cfg.SpamCooldown)
	}
}

func TestSpamCooldownEnvOverride(t *testing.T) {
	t.Setenv("SPAM_COOLDOWN_SEC", "25")
	cfg := Load()
	if cfg.SpamCooldown != 25*time.Second {
		t.Fatalf("SPAM_COOLDOWN_SEC=25 should give 25s, got %v", cfg.SpamCooldown)
	}
}

func TestSpamCooldownZeroDisablesAndNegativeClamps(t *testing.T) {
	t.Setenv("SPAM_COOLDOWN_SEC", "0")
	if cfg := Load(); cfg.SpamCooldown != 0 {
		t.Fatalf("SPAM_COOLDOWN_SEC=0 should disable, got %v", cfg.SpamCooldown)
	}
	t.Setenv("SPAM_COOLDOWN_SEC", "-5")
	if cfg := Load(); cfg.SpamCooldown != 0 {
		t.Fatalf("negative SPAM_COOLDOWN_SEC should clamp to 0, got %v", cfg.SpamCooldown)
	}
}

func TestMusicConfigDefaultsAndClamp(t *testing.T) {
	t.Setenv("MUSIC_MAX_SEC", "")
	t.Setenv("YTDLP_BINARY", "")
	cfg := Load()
	if cfg.MusicMaxSec != 600 {
		t.Fatalf("default MUSIC_MAX_SEC should be 600, got %d", cfg.MusicMaxSec)
	}
	if cfg.YtDlpBinary != "yt-dlp" {
		t.Fatalf("default YTDLP_BINARY should be yt-dlp, got %q", cfg.YtDlpBinary)
	}
	t.Setenv("MUSIC_MAX_SEC", "5")
	if got := Load().MusicMaxSec; got != 30 {
		t.Fatalf("MUSIC_MAX_SEC=5 should clamp to 30, got %d", got)
	}
	t.Setenv("MUSIC_MAX_SEC", "99999")
	if got := Load().MusicMaxSec; got != 1800 {
		t.Fatalf("MUSIC_MAX_SEC=99999 should clamp to 1800, got %d", got)
	}
	t.Setenv("YTDLP_BINARY", "/opt/yt-dlp")
	if got := Load().YtDlpBinary; got != "/opt/yt-dlp" {
		t.Fatalf("YTDLP_BINARY override ignored, got %q", got)
	}
}

func TestMusicSourceConfig(t *testing.T) {
	t.Setenv("MUSIC_SOURCE", "")
	if got := Load().MusicSource; got != "auto" {
		t.Fatalf("default MUSIC_SOURCE should be auto, got %q", got)
	}
	t.Setenv("MUSIC_SOURCE", "soundcloud")
	if got := Load().MusicSource; got != "soundcloud" {
		t.Fatalf("MUSIC_SOURCE=soundcloud ignored, got %q", got)
	}
	t.Setenv("MUSIC_SOURCE", "bogus")
	if got := Load().MusicSource; got != "auto" {
		t.Fatalf("invalid MUSIC_SOURCE should fall back to auto, got %q", got)
	}
}

func TestHermesCodexConfigOverrides(t *testing.T) {
	t.Setenv("LLM_PROVIDER", "hermes-codex")
	t.Setenv("HERMES_BINARY", "/opt/hermes")
	t.Setenv("LLM_MODEL", "gpt-6-luna")
	cfg := Load()
	if cfg.LLMProvider != "hermes-codex" || cfg.HermesBinary != "/opt/hermes" || cfg.LLMModel != "gpt-6-luna" {
		t.Fatalf("unexpected Hermes Codex config: provider=%q binary=%q model=%q", cfg.LLMProvider, cfg.HermesBinary, cfg.LLMModel)
	}
}

func TestDefaultAgyPreambleUsesCasualIndonesian(t *testing.T) {
	t.Setenv("AGY_SYSTEM_PREAMBLE", "")
	p := Load().AgySystemPreamble
	for _, forbidden := range []string{"Basa Jawa", "Malangan", "Boso Walikan", "Umak iku"} {
		if strings.Contains(p, forbidden) {
			t.Errorf("default preamble contains %q", forbidden)
		}
	}
	if !strings.Contains(strings.ToLower(p), "bahasa indonesia") {
		t.Errorf("default preamble should direct replies to Indonesian: %q", p)
	}
}
