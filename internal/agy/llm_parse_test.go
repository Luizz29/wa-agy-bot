package agy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseLLMReplyPlainCompletion(t *testing.T) {
	raw := []byte(`{"choices":[{"message":{"role":"assistant","content":"  2  "}}]}`)
	got, err := parseLLMReply(raw)
	if err != nil {
		t.Fatalf("valid completion must parse: %v", err)
	}
	if got != "2" {
		t.Fatalf("reply = %q, want trimmed \"2\"", got)
	}
}

func TestParseLLMReplyWithSSETrailer(t *testing.T) {
	raw := []byte(`{"choices":[{"message":{"role":"assistant","content":"halo sam"}}]}` + "data: [DONE]\n\n")
	got, err := parseLLMReply(raw)
	if err != nil || got != "halo sam" {
		t.Fatalf("reply=%q err=%v", got, err)
	}
}

func TestParseLLMReplyRejectsBadBodies(t *testing.T) {
	for _, bad := range [][]byte{[]byte(`not json`), []byte(`{"error":"nope"}`), []byte(`{"choices":[]}`)} {
		if _, err := parseLLMReply(bad); err == nil {
			t.Fatalf("bad body %q must be rejected", bad)
		}
	}
}

func TestParseLLMReplyEmptyContent(t *testing.T) {
	got, err := parseLLMReply([]byte(`{"choices":[{"message":{"content":""}}]}`))
	if err != nil || got != "" {
		t.Fatalf("empty content got %q / %v", got, err)
	}
}

func TestParseHermesStreamJSONResult(t *testing.T) {
	raw := []byte("{\"type\":\"system\"}\nSession: ignored\n{\"type\":\"text\",\"text\":\"intermediate\"}\n{\"type\":\"result\",\"exit_code\":0,\"text\":\" final answer \"}\n")
	got, err := parseHermesStreamReply(raw)
	if err != nil || got != "final answer" {
		t.Fatalf("reply=%q err=%v", got, err)
	}
}

func TestParseHermesStreamJSONRejectsFailure(t *testing.T) {
	for _, raw := range [][]byte{[]byte("not-json\n"), []byte("{\"type\":\"result\",\"exit_code\":1,\"text\":\"failed\"}\n")} {
		if _, err := parseHermesStreamReply(raw); err == nil {
			t.Fatalf("expected parse failure for %q", raw)
		}
	}
}

func TestHermesImagePathUsesOnlyWorkspaceImages(t *testing.T) {
	workspace := t.TempDir()
	imagePath := filepath.Join(workspace, "media", "photo.jpg")
	if err := os.MkdirAll(filepath.Dir(imagePath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(imagePath, []byte("image bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := hermesImagePath([]Attachment{{Kind: "image", MIMEType: "image/jpeg", FilePath: imagePath}}, workspace); got != imagePath {
		t.Fatalf("image path = %q, want %q", got, imagePath)
	}
	if got := hermesImagePath([]Attachment{{Kind: "document", MIMEType: "image/jpeg", FilePath: imagePath}}, workspace); got != "" {
		t.Fatalf("document unexpectedly accepted as image: %q", got)
	}
	outside := filepath.Join(t.TempDir(), "outside.jpg")
	if err := os.WriteFile(outside, []byte("image bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := hermesImagePath([]Attachment{{Kind: "image", MIMEType: "image/jpeg", FilePath: outside}}, workspace); got != "" {
		t.Fatalf("image outside workspace accepted: %q", got)
	}
}

func TestHermesCodexArgsIncludeAttachedImage(t *testing.T) {
	args := hermesCodexArgs("gpt-6-luna", "/tmp/user-image.png")
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--image /tmp/user-image.png") {
		t.Fatalf("image not attached in args: %v", args)
	}
}
