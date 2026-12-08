package features

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"go.mau.fi/whatsmeow"
	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"

	"wa-agy-bot/internal/bot"
)

func buildAudioStickerMessage(parts *waE2E.Message) *waE2E.Message {
	if parts == nil || parts.GetStickerMessage() == nil || parts.GetAudioMessage() == nil {
		return nil
	}
	sticker := parts.GetStickerMessage()
	sticker.Audio = &waE2E.StickerMessage_AudioMessage{AudioMessage: parts.GetAudioMessage()}
	return &waE2E.Message{StickerMessage: sticker}
}

func findAudioStickerSource(msg *waE2E.Message) (*waE2E.AudioMessage, *waE2E.VideoMessage, bool) {
	if msg == nil {
		return nil, nil, false
	}
	if audio := msg.GetAudioMessage(); audio != nil {
		return audio, nil, true
	}
	if video := msg.GetVideoMessage(); video != nil {
		return nil, video, true
	}
	quoted := bot.ExtractQuotedMessage(msg)
	if quoted == nil {
		return nil, nil, false
	}
	if audio := quoted.GetAudioMessage(); audio != nil {
		return audio, nil, true
	}
	if video := quoted.GetVideoMessage(); video != nil {
		return nil, video, true
	}
	return nil, nil, false
}

func convertVideoToSoundSticker(inputPath, outputDir string, seconds uint32) (string, string, error) {
	if seconds == 0 || seconds > 30 {
		return "", "", fmt.Errorf("invalid duration %d", seconds)
	}
	visualSeconds := seconds
	if visualSeconds > 10 {
		visualSeconds = 10
	}
	webpPath := filepath.Join(outputDir, "sticker.webp")
	oggPath := filepath.Join(outputDir, "audio.ogg")
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	run := func(args ...string) error {
		cmd := exec.CommandContext(ctx, "ffmpeg", append([]string{"-y", "-nostdin", "-hide_banner", "-loglevel", "error"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("ffmpeg: %w (%s)", err, string(out))
		}
		return nil
	}
	if err := run("-t", fmt.Sprint(seconds), "-i", inputPath, "-vn", "-c:a", "libopus", "-b:a", "32k", "-ac", "1", "-ar", "48000", "-f", "ogg", oggPath); err != nil {
		return "", "", fmt.Errorf("extract opus audio: %w", err)
	}
	if info, err := os.Stat(oggPath); err != nil || info.Size() == 0 {
		return "", "", fmt.Errorf("video has no usable audio")
	}

	settings := []struct{ fps, quality int }{{15, 60}, {12, 50}, {10, 40}, {8, 30}, {6, 20}, {5, 12}, {4, 6}, {2, 3}, {1, 1}}
	filter := "scale=512:512:force_original_aspect_ratio=decrease,format=rgba,pad=512:512:(ow-iw)/2:(oh-ih)/2:color=0x00000000"
	for _, setting := range settings {
		_ = os.Remove(webpPath)
		err := run("-t", fmt.Sprint(visualSeconds), "-i", inputPath, "-an", "-vf", fmt.Sprintf("fps=%d,%s", setting.fps, filter), "-c:v", "libwebp", "-lossless", "0", "-q:v", fmt.Sprint(setting.quality), "-compression_level", "4", "-loop", "0", webpPath)
		if err != nil {
			return "", "", fmt.Errorf("encode animated webp: %w", err)
		}
		if info, err := os.Stat(webpPath); err == nil && info.Size() > 0 && info.Size() <= 500*1024 {
			return webpPath, oggPath, nil
		}
	}
	return "", "", fmt.Errorf("animated sticker exceeds 500 KB")
}

func registerAudioStickerCommand(r *bot.Router, prefix string) {
	r.RegisterCommand(bot.Command{Name: "saudio", Category: "🎨 Creative & Sticker Studio", Usage: fmt.Sprintf("%ssaudio (attach/reply to video 1–30 detik)", prefix), Description: "Ubah video menjadi stiker animasi bersuara WhatsApp", Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
		_, video, ok := findAudioStickerSource(ic.Event.Message)
		if !ok {
			return ic.Reply(ctx, fmt.Sprintf("Kirim atau balas video dengan `%ssaudio` ya.", prefix))
		}
		if video == nil {
			return ic.Reply(ctx, fmt.Sprintf("Kirim atau balas video dengan `%ssaudio` ya — sound sticker butuh gambar animasi dan audio.", prefix))
		}
		seconds := video.GetSeconds()
		if seconds == 0 || seconds > 30 {
			return ic.Reply(ctx, "Durasi video sound sticker harus 1–30 detik ya.")
		}
		videoData, err := ic.Client.WA.Download(ctx, video)
		if err != nil {
			return fmt.Errorf("download video for sound sticker: %w", err)
		}
		tmpDir, err := os.MkdirTemp("", "wa-saudio-*")
		if err != nil {
			return fmt.Errorf("prepare sound sticker: %w", err)
		}
		defer os.RemoveAll(tmpDir)
		inputPath := filepath.Join(tmpDir, "video")
		if err = os.WriteFile(inputPath, videoData, 0600); err != nil {
			return fmt.Errorf("save sound sticker video: %w", err)
		}
		webpPath, oggPath, err := convertVideoToSoundSticker(inputPath, tmpDir, seconds)
		if err != nil {
			return ic.Reply(ctx, "Gagal bikin sound sticker. Pastikan videonya punya audio dan ukuran filenya tidak terlalu besar.")
		}
		webpData, err := os.ReadFile(webpPath)
		if err != nil {
			return fmt.Errorf("read animated sticker: %w", err)
		}
		audioData, err := os.ReadFile(oggPath)
		if err != nil {
			return fmt.Errorf("read sticker audio: %w", err)
		}
		stickerUp, err := ic.Client.WA.Upload(ctx, webpData, whatsmeow.MediaImage)
		if err != nil {
			return fmt.Errorf("upload animated sticker: %w", err)
		}
		audioUp, err := ic.Client.WA.Upload(ctx, audioData, whatsmeow.MediaAudio)
		if err != nil {
			return fmt.Errorf("upload sticker audio: %w", err)
		}
		dim := uint32(512)
		participant := ic.Event.Info.Sender.ToNonAD().String()
		parts := &waE2E.Message{
			StickerMessage: &waE2E.StickerMessage{URL: &stickerUp.URL, DirectPath: &stickerUp.DirectPath, MediaKey: stickerUp.MediaKey, FileEncSHA256: stickerUp.FileEncSHA256, FileSHA256: stickerUp.FileSHA256, FileLength: &stickerUp.FileLength, Mimetype: proto.String("image/webp"), Width: &dim, Height: &dim, IsAnimated: proto.Bool(true), ContextInfo: &waE2E.ContextInfo{StanzaID: proto.String(string(ic.Event.Info.ID)), Participant: proto.String(participant), QuotedMessage: ic.Event.Message}},
			AudioMessage:   &waE2E.AudioMessage{URL: &audioUp.URL, DirectPath: &audioUp.DirectPath, MediaKey: audioUp.MediaKey, FileEncSHA256: audioUp.FileEncSHA256, FileSHA256: audioUp.FileSHA256, FileLength: &audioUp.FileLength, Mimetype: proto.String("audio/ogg; codecs=opus"), Seconds: &seconds, PTT: proto.Bool(true)},
		}
		_, err = ic.Client.WA.SendMessage(ctx, ic.Event.Info.Chat, buildAudioStickerMessage(parts))
		return err
	}})
}
