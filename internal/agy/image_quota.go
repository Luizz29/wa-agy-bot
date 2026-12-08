package agy

import (
	"strings"
	"time"
)

const (
	dailyImageLimit       = 3
	unlimitedImagePhone   = "6285109530999"
	imageQuotaBlockedText = "Jatah analisis gambar hari ini sudah habis (maksimal 3 gambar per orang). Coba lagi besok."
)

func imageQuotaUserKey(sender string) string {
	user := strings.TrimSpace(strings.SplitN(sender, "@", 2)[0])
	user = strings.SplitN(user, ":", 2)[0]
	var digits strings.Builder
	for _, r := range user {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	if digits.Len() == 0 {
		return strings.ToLower(strings.TrimSpace(sender))
	}
	phone := digits.String()
	if strings.HasPrefix(phone, "0") {
		phone = "62" + phone[1:]
	}
	return phone
}

func unlimitedImageUser(sender string) bool {
	return imageQuotaUserKey(sender) == unlimitedImagePhone
}

func imageQuotaDay(now time.Time) string {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.Local
	}
	return now.In(loc).Format("2006-01-02")
}

func hasImageAttachment(atts []Attachment) bool {
	for _, attachment := range atts {
		if (attachment.Kind == "image" || attachment.Kind == "sticker") &&
			strings.HasPrefix(strings.ToLower(strings.TrimSpace(attachment.MIMEType)), "image/") {
			return true
		}
	}
	return false
}
