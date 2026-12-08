package bot

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types/events"

	"wa-agy-bot/internal/agy"
)

type mediaDescriptor struct {
	downloadable whatsmeow.DownloadableMessage
	kind         string
	mimeType     string
	origFileName string
}

// HasMedia returns true if the message directly carries a downloadable attachment.
func HasMedia(msg *waE2E.Message) bool {
	_, ok := inspectMessageMedia(msg)
	return ok
}

// HasMediaOrQuotedMedia returns true if either the message itself or the message it
// replies to (quotes) carries a downloadable attachment.
func HasMediaOrQuotedMedia(msg *waE2E.Message) bool {
	if HasMedia(msg) {
		return true
	}
	return HasMedia(ExtractQuotedMessage(msg))
}

// ExtractQuotedMessage returns the quoted message if the user replied to an earlier message.
func ExtractQuotedMessage(msg *waE2E.Message) *waE2E.Message {
	if msg == nil {
		return nil
	}
	if ext := msg.GetExtendedTextMessage(); ext != nil && ext.GetContextInfo() != nil {
		return ext.GetContextInfo().GetQuotedMessage()
	}
	if img := msg.GetImageMessage(); img != nil && img.GetContextInfo() != nil {
		return img.GetContextInfo().GetQuotedMessage()
	}
	if vid := msg.GetVideoMessage(); vid != nil && vid.GetContextInfo() != nil {
		return vid.GetContextInfo().GetQuotedMessage()
	}
	if doc := msg.GetDocumentMessage(); doc != nil && doc.GetContextInfo() != nil {
		return doc.GetContextInfo().GetQuotedMessage()
	}
	return nil
}

// QuotedStanzaID returns the stanza ID of the message being replied to, if any.
func QuotedStanzaID(msg *waE2E.Message) string {
	if msg == nil {
		return ""
	}
	if ext := msg.GetExtendedTextMessage(); ext != nil && ext.GetContextInfo() != nil {
		return ext.GetContextInfo().GetStanzaID()
	}
	if img := msg.GetImageMessage(); img != nil && img.GetContextInfo() != nil {
		return img.GetContextInfo().GetStanzaID()
	}
	if vid := msg.GetVideoMessage(); vid != nil && vid.GetContextInfo() != nil {
		return vid.GetContextInfo().GetStanzaID()
	}
	if doc := msg.GetDocumentMessage(); doc != nil && doc.GetContextInfo() != nil {
		return doc.GetContextInfo().GetStanzaID()
	}
	if stk := msg.GetStickerMessage(); stk != nil && stk.GetContextInfo() != nil {
		return stk.GetContextInfo().GetStanzaID()
	}
	if aud := msg.GetAudioMessage(); aud != nil && aud.GetContextInfo() != nil {
		return aud.GetContextInfo().GetStanzaID()
	}
	return ""
}

func inspectMessageMedia(msg *waE2E.Message) (mediaDescriptor, bool) {
	if msg == nil {
		return mediaDescriptor{}, false
	}
	if img := msg.GetImageMessage(); img != nil {
		return mediaDescriptor{
			downloadable: img,
			kind:         "image",
			mimeType:     nonEmpty(img.GetMimetype(), "image/jpeg"),
		}, true
	}
	if stk := msg.GetStickerMessage(); stk != nil {
		return mediaDescriptor{
			downloadable: stk,
			kind:         "sticker",
			mimeType:     nonEmpty(stk.GetMimetype(), "image/webp"),
		}, true
	}
	if doc := msg.GetDocumentMessage(); doc != nil {
		return mediaDescriptor{
			downloadable: doc,
			kind:         "document",
			mimeType:     nonEmpty(doc.GetMimetype(), "application/octet-stream"),
			origFileName: doc.GetFileName(),
		}, true
	}
	if aud := msg.GetAudioMessage(); aud != nil {
		return mediaDescriptor{
			downloadable: aud,
			kind:         "audio",
			mimeType:     nonEmpty(aud.GetMimetype(), "audio/ogg"),
		}, true
	}
	if vid := msg.GetVideoMessage(); vid != nil {
		return mediaDescriptor{
			downloadable: vid,
			kind:         "video",
			mimeType:     nonEmpty(vid.GetMimetype(), "video/mp4"),
		}, true
	}
	return mediaDescriptor{}, false
}

// DownloadImageBytes downloads raw image/sticker bytes from evt.Message (or its quoted message).
func (c *Client) DownloadImageBytes(ctx context.Context, evt *events.Message) ([]byte, string, error) {
	desc, ok := inspectMessageMedia(evt.Message)
	if !ok || (desc.kind != "image" && desc.kind != "sticker") {
		desc, ok = inspectMessageMedia(ExtractQuotedMessage(evt.Message))
	}
	if !ok || (desc.kind != "image" && desc.kind != "sticker") {
		return nil, "", fmt.Errorf("no image found — attach a photo or swipe-reply to an existing photo")
	}
	data, err := c.WA.Download(ctx, desc.downloadable)
	if err != nil {
		return nil, "", fmt.Errorf("download image: %w", err)
	}
	return data, desc.mimeType, nil
}

// DownloadMediaForAgy downloads any media attached to evt.Message (or its quoted message
// when includeQuoted is true) into workspaceDir/media and returns Attachment descriptors
// ready for `agy` to inspect via `read_file`.
func (c *Client) DownloadMediaForAgy(
	ctx context.Context,
	evt *events.Message,
	workspaceDir string,
	includeQuoted bool,
) ([]agy.Attachment, error) {
	desc, ok := inspectMessageMedia(evt.Message)
	if !ok && includeQuoted {
		desc, ok = inspectMessageMedia(ExtractQuotedMessage(evt.Message))
	}
	if !ok {
		return nil, nil
	}

	mediaDir := filepath.Join(workspaceDir, "media")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		return nil, fmt.Errorf("prepare media folder: %w", err)
	}
	pruneOldMediaFiles(mediaDir, 24*time.Hour)

	data, err := c.WA.Download(ctx, desc.downloadable)
	if err != nil {
		return nil, fmt.Errorf("download WhatsApp %s: %w", desc.kind, err)
	}

	ext := chooseExtension(desc.mimeType, desc.origFileName)
	safeID := sanitizeID(string(evt.Info.ID))
	filename := fmt.Sprintf("wa_%d_%s%s", time.Now().UnixMilli(), safeID, ext)
	absPath, err := filepath.Abs(filepath.Join(mediaDir, filename))
	if err != nil {
		return nil, err
	}

	if err := os.WriteFile(absPath, data, 0o644); err != nil {
		return nil, fmt.Errorf("write media file: %w", err)
	}

	return []agy.Attachment{
		{
			Kind:     desc.kind,
			MIMEType: desc.mimeType,
			FilePath: absPath,
		},
	}, nil
}

func chooseExtension(mimeType, origFileName string) string {
	if origFileName != "" {
		if ext := strings.ToLower(filepath.Ext(origFileName)); len(ext) >= 2 && len(ext) <= 8 {
			return ext
		}
	}
	baseMime := strings.ToLower(strings.TrimSpace(strings.Split(mimeType, ";")[0]))
	switch baseMime {
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "application/pdf":
		return ".pdf"
	case "text/plain":
		return ".txt"
	case "text/csv":
		return ".csv"
	case "audio/ogg":
		return ".ogg"
	case "audio/mpeg", "audio/mp3":
		return ".mp3"
	case "audio/mp4", "audio/aac":
		return ".m4a"
	case "video/mp4":
		return ".mp4"
	default:
		return ".bin"
	}
}

func sanitizeID(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
		if b.Len() >= 16 {
			break
		}
	}
	if b.Len() == 0 {
		return "msg"
	}
	return b.String()
}

func pruneOldMediaFiles(dir string, maxAge time.Duration) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-maxAge)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

func nonEmpty(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return fallback
}
