package agy

import (
	"testing"
	"time"
)

func TestUnlimitedImageUserAcceptsLocalAndInternationalPhoneForms(t *testing.T) {
	for _, sender := range []string{
		"085109530999@s.whatsapp.net",
		"6285109530999@s.whatsapp.net",
		"6285109530999:4@s.whatsapp.net",
	} {
		if !unlimitedImageUser(sender) {
			t.Errorf("unlimitedImageUser(%q) = false, want true", sender)
		}
	}
}

func TestUnlimitedImageUserDoesNotExemptOtherSenders(t *testing.T) {
	for _, sender := range []string{"6285109530998@s.whatsapp.net", "085109530998@s.whatsapp.net", "12345@lid"} {
		if unlimitedImageUser(sender) {
			t.Errorf("unlimitedImageUser(%q) = true, want false", sender)
		}
	}
}

func TestImageQuotaDayUsesJakartaCalendarDate(t *testing.T) {
	got := imageQuotaDay(time.Date(2026, 11, 24, 16, 30, 0, 0, time.UTC))
	if got != "2026-11-24" {
		t.Fatalf("imageQuotaDay() = %q, want 2026-11-24", got)
	}
	got = imageQuotaDay(time.Date(2026, 11, 24, 18, 0, 0, 0, time.UTC))
	if got != "2026-11-25" {
		t.Fatalf("imageQuotaDay() = %q, want 2026-11-25", got)
	}
}
