package features

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"path/filepath"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/types"
	_ "golang.org/x/image/webp"
)

func TestBuildImageStickerAndTextBadgeStickerWebP(t *testing.T) {
	// Create a synthetic 200x100 PNG image
	src := image.NewNRGBA(image.Rect(0, 0, 200, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 200; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 140, B: 0, A: 255})
		}
	}
	var rawPNG bytes.Buffer
	if err := png.Encode(&rawPNG, src); err != nil {
		t.Fatalf("encode sample png: %v", err)
	}

	webpSticker, err := BuildImageStickerWebP(rawPNG.Bytes(), "WHEN CODE", "WORKS FIRST TRY")
	if err != nil {
		t.Fatalf("BuildImageStickerWebP failed: %v", err)
	}
	decoded, _, err := image.Decode(bytes.NewReader(webpSticker))
	if err != nil {
		t.Fatalf("decode generated WebP sticker failed: %v", err)
	}
	if decoded.Bounds().Dx() != 512 || decoded.Bounds().Dy() != 512 {
		t.Fatalf("expected 512x512 sticker, got %v", decoded.Bounds())
	}

	badgeSticker, err := BuildTextBadgeStickerWebP("LAGI CODING GO + WHATSMEOW")
	if err != nil {
		t.Fatalf("BuildTextBadgeStickerWebP failed: %v", err)
	}
	decodedBadge, _, err := image.Decode(bytes.NewReader(badgeSticker))
	if err != nil {
		t.Fatalf("decode text badge WebP failed: %v", err)
	}
	if decodedBadge.Bounds().Dx() != 512 || decodedBadge.Bounds().Dy() != 512 {
		t.Fatalf("expected 512x512 badge sticker, got %v", decodedBadge.Bounds())
	}
}

func TestRenderQRCodePNGAndParseAIPollJSON(t *testing.T) {
	qrPNG, err := RenderQRCodePNG("https://antigravity.google")
	if err != nil {
		t.Fatalf("RenderQRCodePNG failed: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(qrPNG))
	if err != nil {
		t.Fatalf("decode QR PNG failed: %v", err)
	}
	if img.Bounds().Dx() < 200 {
		t.Fatalf("expected high-res QR image, got %v", img.Bounds())
	}

	q, opts, err := parseAIPollJSON("```json\n{\"question\":\"Lunch?\",\"options\":[\"Ramen\",\"Sushi\",\"Padang\"]}\n```")
	if err != nil {
		t.Fatalf("parseAIPollJSON failed: %v", err)
	}
	if q != "Lunch?" || len(opts) != 3 {
		t.Fatalf("unexpected parsed poll: %q %v", q, opts)
	}
}

func TestFindParticipantByMentionLocalOrSuffixNumber(t *testing.T) {
	participants := []types.GroupParticipant{
		{
			JID:         types.NewJID("99887766@lid", types.HiddenUserServer),
			LID:         types.NewJID("99887766", types.HiddenUserServer),
			PhoneNumber: types.NewJID("6297217612", types.DefaultUserServer),
		},
		{
			JID:         types.NewJID("628123456789", types.DefaultUserServer),
			PhoneNumber: types.NewJID("628123456789", types.DefaultUserServer),
		},
	}

	// 1. User types `@097217612` -> normalizes `0...` -> `6297217612` and resolves LID participant!
	p, ok := findParticipant(participants, "@097217612")
	if !ok || p.LID.User != "99887766" {
		t.Fatalf("expected @097217612 to resolve participant 1, got %+v %v", p, ok)
	}

	// 2. User taps WhatsApp @mention (which sends LID `99887766`)
	p, ok = findParticipant(participants, "99887766")
	if !ok || p.PhoneNumber.User != "6297217612" {
		t.Fatalf("expected LID mention to resolve participant 1, got %+v %v", p, ok)
	}

	// 3. User types `@08123456789`
	p, ok = findParticipant(participants, "08123456789")
	if !ok || p.PhoneNumber.User != "628123456789" {
		t.Fatalf("expected 08123456789 to resolve participant 2, got %+v %v", p, ok)
	}
}

func TestCalcShorthandQuizSocialAndReminders(t *testing.T) {
	// 1. Safe AST math calculator with Indonesian k / jt shorthand & sqrt / ^
	val, err := EvalMathExpression("(350k * 1.1) + sqrt(144) + 2^10")
	if err != nil {
		t.Fatalf("EvalMathExpression failed: %v", err)
	}
	expected := 385000.0 + 12.0 + 1024.0
	if math.Abs(val-expected) > 0.01 {
		t.Fatalf("expected %v, got %v", expected, val)
	}

	// 2. Flexible amount parser
	amt, err := ParseFlexibleAmount("1.5jt")
	if err != nil || amt != 1_500_000 {
		t.Fatalf("expected 1500000, got %v (%v)", amt, err)
	}

	// 3. Quiz JSON parser
	q, err := parseQuizJSON(`{"question":"Capital of Indonesia?","options":["Bandung","Jakarta","Surabaya","Medan"],"answer":"b","explanation":"Jakarta!"}`)
	if err != nil || q.Answer != "B" {
		t.Fatalf("parseQuizJSON failed: %+v %v", q, err)
	}

	// 4. SocialStore daily streak + AFK
	tmp := t.TempDir()
	social, err := NewSocialStore(filepath.Join(tmp, "social.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	p1, ok, _ := social.ClaimDaily("u1@s.whatsapp.net", "Alfa", now)
	if !ok || p1.Streak != 1 {
		t.Fatalf("expected first daily claim streak=1, got %+v %v", p1, ok)
	}
	if _, ok2, _ := social.ClaimDaily("u1@s.whatsapp.net", "Alfa", now.Add(2*time.Hour)); ok2 {
		t.Fatal("expected cooldown on second daily claim within 20h")
	}
	p2, ok3, _ := social.ClaimDaily("u1@s.whatsapp.net", "Alfa", now.Add(24*time.Hour))
	if !ok3 || p2.Streak != 2 {
		t.Fatalf("expected streak=2 next day, got %+v %v", p2, ok3)
	}

	social.SetAFK("u1@s.whatsapp.net", "Alfa", "Lagi ngopi")
	if st, isAFK := social.GetAFK("u1@s.whatsapp.net"); !isAFK || st.Reason != "Lagi ngopi" {
		t.Fatalf("expected AFK state, got %+v %v", st, isAFK)
	}
	if _, wasAFK := social.ClearAFK("u1@s.whatsapp.net"); !wasAFK {
		t.Fatal("expected ClearAFK to return true")
	}

	// 5. ProductivityStore due reminder popping
	prod, err := NewProductivityStore(filepath.Join(tmp, "prod.json"))
	if err != nil {
		t.Fatal(err)
	}
	prod.AddReminder(ReminderItem{ID: "due", ChatJID: "123@g.us", SenderJID: "u1@s.whatsapp.net", Message: "Standup!", FireAt: now.Add(-1 * time.Second)})
	prod.AddReminder(ReminderItem{ID: "future", ChatJID: "123@g.us", SenderJID: "u1@s.whatsapp.net", Message: "Later", FireAt: now.Add(1 * time.Hour)})
	due := prod.PopDueReminders(now)
	if len(due) != 1 || due[0].ID != "due" {
		t.Fatalf("expected 1 due reminder, got %+v", due)
	}
}
