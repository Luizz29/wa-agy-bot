package features

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func TestBuildAudioStickerEmbedsAudioInsideAnimatedSticker(t *testing.T) {
	input := &waE2E.Message{
		StickerMessage: &waE2E.StickerMessage{Mimetype: proto.String("image/webp"), IsAnimated: proto.Bool(true)},
		AudioMessage:   &waE2E.AudioMessage{Mimetype: proto.String("audio/ogg; codecs=opus"), PTT: proto.Bool(true)},
	}
	got := buildAudioStickerMessage(input)
	sticker := got.GetStickerMessage()
	if sticker == nil {
		t.Fatal("expected StickerMessage, not top-level AudioStickerMessage")
	}
	if !sticker.GetIsAnimated() || sticker.GetMimetype() != "image/webp" {
		t.Fatal("sticker metadata not preserved")
	}
	if sticker.GetAudioMessage().GetMimetype() != "audio/ogg; codecs=opus" || !sticker.GetAudioMessage().GetPTT() {
		t.Fatal("audio was not embedded in StickerMessage field 26")
	}
	if got.GetAudioStickerMessage() != nil {
		t.Fatal("must not use top-level audioStickerMessage field 134")
	}
}

func TestBuildAudioStickerRejectsMissingParts(t *testing.T) {
	if got := buildAudioStickerMessage(&waE2E.Message{AudioMessage: &waE2E.AudioMessage{}}); got != nil {
		t.Fatal("expected missing sticker to be rejected")
	}
	if got := buildAudioStickerMessage(&waE2E.Message{StickerMessage: &waE2E.StickerMessage{}}); got != nil {
		t.Fatal("expected missing audio to be rejected")
	}
}

func TestConvertVideoToSoundStickerCreatesAnimatedWebPAndOpus(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "input.mp4")
	cmd := exec.Command("ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=320x240:rate=10:duration=30", "-f", "lavfi", "-i", "sine=frequency=880:duration=30", "-shortest", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", input)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("create fixture: %v: %s", err, out)
	}

	webp, ogg, err := convertVideoToSoundSticker(input, dir, 30)
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	webpInfo, err := os.Stat(webp)
	if err != nil || webpInfo.Size() == 0 || webpInfo.Size() > 500*1024 {
		t.Fatalf("invalid webp: info=%v err=%v", webpInfo, err)
	}
	oggInfo, err := os.Stat(ogg)
	if err != nil || oggInfo.Size() == 0 {
		t.Fatalf("invalid ogg: info=%v err=%v", oggInfo, err)
	}
	if out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "a:0", "-show_entries", "stream=codec_name", "-of", "default=nw=1:nk=1", ogg).CombinedOutput(); err != nil || string(out) != "opus\n" {
		t.Fatalf("expected opus audio, got %q err=%v", out, err)
	}
}

func TestFindAudioStickerSourceAcceptsVideoAndQuotedVideo(t *testing.T) {
	video := &waE2E.VideoMessage{Seconds: proto.Uint32(7)}
	tests := []struct {
		name string
		msg  *waE2E.Message
	}{
		{"attached video", &waE2E.Message{VideoMessage: video}},
		{"quoted video", &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{ContextInfo: &waE2E.ContextInfo{QuotedMessage: &waE2E.Message{VideoMessage: video}}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, got, ok := findAudioStickerSource(tt.msg)
			if !ok || got == nil {
				t.Fatal("expected video source")
			}
		})
	}
}

func TestFindAudioStickerSourceRejectsImage(t *testing.T) {
	if _, _, ok := findAudioStickerSource(&waE2E.Message{ImageMessage: &waE2E.ImageMessage{}}); ok {
		t.Fatal("image must not be accepted as audio/video source")
	}
}
