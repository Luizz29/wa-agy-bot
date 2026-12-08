package features

import (
	"strings"
	"testing"
)

func TestParseMusicTrackOutput(t *testing.T) {
	out := "/tmp/wa-music-123/track.m4a\nRick Astley - Never Gonna Give You Up\n213\n"
	tr, err := parseMusicTrackOutput(out)
	if err != nil {
		t.Fatalf("valid yt-dlp output must parse: %v", err)
	}
	if tr.Path != "/tmp/wa-music-123/track.m4a" {
		t.Fatalf("path = %q", tr.Path)
	}
	if tr.Title != "Rick Astley - Never Gonna Give You Up" {
		t.Fatalf("title = %q", tr.Title)
	}
	if tr.Duration != 213 {
		t.Fatalf("duration = %v, want 213", tr.Duration)
	}
}

func TestParseMusicTrackOutputRejectsGarbage(t *testing.T) {
	for _, bad := range []string{"", "ERROR: video unavailable", "/tmp/x/track.m4a\n\n213"} {
		if _, err := parseMusicTrackOutput(bad); err == nil {
			t.Fatalf("garbage output %q must be rejected", bad)
		}
	}
}

func TestParseMusicTrackOutputUnknownDuration(t *testing.T) {
	tr, err := parseMusicTrackOutput("/tmp/x/track.webm\nLive Stream\nNA\n")
	if err != nil {
		t.Fatalf("NA duration must parse as unknown: %v", err)
	}
	if tr.Duration != 0 {
		t.Fatalf("unknown duration must be 0, got %v", tr.Duration)
	}
}

func TestValidateMusicTrack(t *testing.T) {
	if err := validateMusicTrack(213, 3_400_000, 600); err != nil {
		t.Fatalf("normal track must pass: %v", err)
	}
	if err := validateMusicTrack(0, 1000, 600); err == nil {
		t.Fatal("unknown/live duration must be rejected")
	}
	if err := validateMusicTrack(601, 1000, 600); err == nil {
		t.Fatal("track longer than the max must be rejected")
	}
	if err := validateMusicTrack(300, 16*1024*1024, 600); err == nil {
		t.Fatal("oversized file must be rejected")
	}
	if err := validateMusicTrack(600, 15*1024*1024, 600); err != nil {
		t.Fatalf("boundary values must pass: %v", err)
	}
}

func TestFormatMusicDuration(t *testing.T) {
	cases := map[float64]string{0: "0:00", 5: "0:05", 213: "3:33", 59.6: "1:00", 3600: "60:00"}
	for sec, want := range cases {
		if got := formatMusicDuration(sec); got != want {
			t.Fatalf("formatMusicDuration(%v) = %q, want %q", sec, got, want)
		}
	}
}

func TestMusicCaption(t *testing.T) {
	cap := musicCaption("Never Gonna Give You Up", 213, "Budi", "")
	for _, want := range []string{"Never Gonna Give You Up", "3:33", "Budi"} {
		if !strings.Contains(cap, want) {
			t.Fatalf("caption %q must contain %q", cap, want)
		}
	}
	withSrc := musicCaption("Never Gonna Give You Up", 213, "Budi", "SoundCloud")
	if !strings.Contains(withSrc, "SoundCloud") {
		t.Fatalf("caption %q must mention the source", withSrc)
	}
}

func TestMusicSources(t *testing.T) {
	auto := musicSources("auto")
	if len(auto) != 2 || auto[0].prefix != "ytsearch1:" || auto[1].prefix != "scsearch1:" {
		t.Fatalf("auto must try YouTube then SoundCloud, got %+v", auto)
	}
	if got := musicSources("youtube"); len(got) != 1 || got[0].prefix != "ytsearch1:" {
		t.Fatalf("youtube mode must only search YouTube, got %+v", got)
	}
	if got := musicSources("soundcloud"); len(got) != 1 || got[0].prefix != "scsearch1:" {
		t.Fatalf("soundcloud mode must only search SoundCloud, got %+v", got)
	}
	if got := musicSources("bogus"); len(got) != 2 {
		t.Fatalf("unknown mode must fall back to auto, got %+v", got)
	}
}
