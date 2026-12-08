package features

import "testing"

func TestParseSlotWebMoveAmount(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  int
		ok    bool
	}{
		{"inbrowser move 500", 500, true},
		{"INBROWSER MOVE 12", 12, true},
		{"inbrowser", 0, false},
		{"inbrowser move 0", 0, false},
		{"inbrowser move -5", 0, false},
		{"inbrowser move 5 extra", 0, false},
	} {
		got, err := parseSlotWebMoveAmount(tc.input)
		if (err == nil) != tc.ok || got != tc.want {
			t.Errorf("parseSlotWebMoveAmount(%q) = %d, %v; want %d, ok=%v", tc.input, got, err, tc.want, tc.ok)
		}
	}
}

func TestSlotWebAccountMappings(t *testing.T) {
	cases := map[string]string{
		"6281236406190": "bendo",
		"6289601619016": "eko",
		"6285109530999": "dodo",
		"6282337690959": "edi",
		"6282132160331": "sugeng",
		"6282132420140": "agos",
	}
	for phone, want := range cases {
		account, ok := slotWebAccountForPhone(phone)
		if !ok || account.Username != want || account.Phone != phone {
			t.Errorf("mapping %q = %+v, %v; want %q", phone, account, ok, want)
		}
	}
	if _, ok := slotWebAccountForPhone("6280000000000"); ok {
		t.Fatal("unknown phone must not resolve to a web wallet")
	}
}
