package features

import (
	"context"
	"fmt"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"wa-agy-bot/internal/bot"
	"wa-agy-bot/internal/config"
)

// musicTrack is the parsed result of a yt-dlp search+download run.
type musicTrack struct {
	Path     string
	Title    string
	Duration float64 // seconds; 0 = unknown or live stream
	Source   string  // catalog the track came from (YouTube / SoundCloud)
}

// parseMusicTrackOutput parses the three --print lines of the music yt-dlp run:
// filepath, title, duration ("NA" when unknown).
func parseMusicTrackOutput(out string) (musicTrack, error) {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) < 3 {
		return musicTrack{}, fmt.Errorf("unexpected yt-dlp output (%d lines)", len(lines))
	}
	path := strings.TrimSpace(lines[0])
	title := strings.TrimSpace(lines[1])
	if path == "" || title == "" {
		return musicTrack{}, fmt.Errorf("empty track path or title in yt-dlp output")
	}
	dur := 0.0
	if raw := strings.TrimSpace(lines[2]); raw != "" && raw != "NA" {
		d, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return musicTrack{}, fmt.Errorf("bad duration %q: %w", raw, err)
		}
		dur = d
	}
	return musicTrack{Path: path, Title: title, Duration: dur}, nil
}

// musicMaxBytes caps the encoded MP3 sent to WhatsApp (15 MB, under the 16 MB
// media auto-download limit).
const musicMaxBytes = 15 * 1024 * 1024

// validateMusicTrack rejects live/unknown streams, overlong tracks and oversized
// files before anything is sent to WhatsApp.
func validateMusicTrack(dur float64, size int64, maxSec int) error {
	if dur <= 0 {
		return fmt.Errorf("durasi tidak diketahui — live stream tidak bisa diputar")
	}
	if dur > float64(maxSec) {
		return fmt.Errorf("lagunya kepanjangan (%.0f detik), maksimal %d detik", dur, maxSec)
	}
	if size > musicMaxBytes {
		return fmt.Errorf("ukuran file lagu terlalu besar (%.1f MB), maksimal 15 MB", float64(size)/(1024*1024))
	}
	return nil
}

// formatMusicDuration renders seconds as m:ss.
func formatMusicDuration(sec float64) string {
	total := int(math.Round(sec))
	if total < 0 {
		total = 0
	}
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}

// musicCaption is the short text reply announcing the track (WhatsApp audio
// messages have no caption field, so it is sent as a separate message).
func musicCaption(title string, dur float64, requester, source string) string {
	cap := fmt.Sprintf("🎵 *%s*\n⏱️ %s • diputerke %s", title, formatMusicDuration(dur), requester)
	if source != "" {
		cap += " • via " + source
	}
	return cap
}

// musicSource is one searchable audio catalog.
type musicSource struct {
	name   string
	prefix string // yt-dlp search prefix, e.g. ytsearch1:
}

// musicSources resolves MUSIC_SOURCE into the ordered search list. YouTube has
// the richest catalog but datacenter IPs are often bot-blocked, so auto mode
// falls back to SoundCloud, which works from VPS addresses.
func musicSources(mode string) []musicSource {
	yt := musicSource{name: "YouTube", prefix: "ytsearch1:"}
	sc := musicSource{name: "SoundCloud", prefix: "scsearch1:"}
	switch mode {
	case "youtube":
		return []musicSource{yt}
	case "soundcloud":
		return []musicSource{sc}
	default:
		return []musicSource{yt, sc}
	}
}

// downloadMusicSource runs one yt-dlp search+download against a catalog and
// returns the parsed track (duration already validated against the cap).
func downloadMusicSource(ctx context.Context, cfg *config.Config, tmpDir, prefix, query string, idx int) (musicTrack, error) {
	dlCtx, cancel := context.WithTimeout(ctx, 150*time.Second)
	defer cancel()
	cmd := exec.CommandContext(dlCtx, cfg.YtDlpBinary,
		"-f", "bestaudio[ext=m4a]/bestaudio/best",
		"--no-playlist", "--socket-timeout", "20", "--max-filesize", "25M", "--no-warnings",
		"-o", filepath.Join(tmpDir, fmt.Sprintf("%d-track.%%(ext)s", idx)),
		"--print", "after_move:filepath", "--print", "title", "--print", "duration",
		prefix+query)
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			log.Printf("[Music] %s search failed for %q: %s", prefix, query, ee.Stderr)
		}
		return musicTrack{}, fmt.Errorf("search failed")
	}
	track, err := parseMusicTrackOutput(string(out))
	if err != nil {
		return musicTrack{}, err
	}
	if err := validateMusicTrack(track.Duration, 0, cfg.MusicMaxSec); err != nil {
		return musicTrack{}, err
	}
	return track, nil
}

// fetchMusicTrack searches the configured catalogs in order (auto: YouTube then
// SoundCloud — YouTube bot-blocks most datacenter IPs), downloads the best audio
// and normalizes it to MP3 128k so every WhatsApp client can play it inline.
func fetchMusicTrack(ctx context.Context, cfg *config.Config, query string) (musicTrack, []byte, error) {
	tmpDir, err := os.MkdirTemp("", "wa-music-")
	if err != nil {
		return musicTrack{}, nil, err
	}
	defer os.RemoveAll(tmpDir)

	var track musicTrack
	found := false
	for i, src := range musicSources(cfg.MusicSource) {
		t, err := downloadMusicSource(ctx, cfg, tmpDir, src.prefix, query, i)
		if err != nil {
			log.Printf("[Music] source %s unavailable for %q: %v", src.name, query, err)
			continue
		}
		t.Source = src.name
		track = t
		found = true
		break
	}
	if !found {
		return musicTrack{}, nil, fmt.Errorf("lagu tidak ditemukan atau gagal diunduh dari semua sumber")
	}

	mp3Path := filepath.Join(tmpDir, "track.mp3")
	ffCtx, ffCancel := context.WithTimeout(ctx, 90*time.Second)
	defer ffCancel()
	ff := exec.CommandContext(ffCtx, "ffmpeg", "-hide_banner", "-loglevel", "error",
		"-i", track.Path, "-vn", "-b:a", "128k", "-ar", "44100", "-ac", "2", "-y", mp3Path)
	if err := ff.Run(); err != nil {
		return musicTrack{}, nil, fmt.Errorf("gagal konversi audio")
	}
	info, err := os.Stat(mp3Path)
	if err != nil {
		return musicTrack{}, nil, err
	}
	if err := validateMusicTrack(track.Duration, info.Size(), cfg.MusicMaxSec); err != nil {
		return musicTrack{}, nil, err
	}
	mp3, err := os.ReadFile(mp3Path)
	if err != nil {
		return musicTrack{}, nil, err
	}
	return track, mp3, nil
}

// RegisterMusicFeatures adds `!play` (`!music`, `!song`): search a song on
// YouTube and send it into the chat as an inline-playable audio message.
// WhatsApp has no bot API for group voice calls, so "play" means sending a
// playable music file — not live streaming into a call.
func RegisterMusicFeatures(r *bot.Router, cfg *config.Config) {
	prefix := cfg.CommandPrefix
	// One download at a time: yt-dlp + ffmpeg are CPU/network heavy.
	busy := make(chan struct{}, 1)
	r.RegisterCommand(bot.Command{
		Name:        "play",
		Aliases:     []string{"music", "song"},
		Category:    "🎵 Music Player",
		Usage:       fmt.Sprintf("%splay <judul lagu>", prefix),
		Description: "Putar lagu dari YouTube dan kirim audio yang bisa diputar langsung di chat",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			query := strings.TrimSpace(ic.RawArgs)
			if query == "" {
				return ic.Reply(ctx, fmt.Sprintf("Usage: `%splay <judul lagu>` — contoh: `%splay never gonna give you up`", prefix, prefix))
			}
			select {
			case busy <- struct{}{}:
				defer func() { <-busy }()
			default:
				return ic.Reply(ctx, "⏳ Ada yang sedang memutar lagu. Tunggu sebentar ya 😄")
			}
			_ = ic.React(ctx, "🔎")
			track, mp3, err := fetchMusicTrack(ctx, cfg, query)
			if err != nil {
				return ic.Reply(ctx, fmt.Sprintf("⚠️ Waduh, %v", err))
			}
			if err := ic.Client.ReplyAudio(ctx, ic.Event, mp3, "audio/mpeg", uint32(track.Duration)); err != nil {
				return fmt.Errorf("send audio: %w", err)
			}
			return ic.Reply(ctx, musicCaption(track.Title, track.Duration, ic.SenderName, track.Source))
		},
	})
}
