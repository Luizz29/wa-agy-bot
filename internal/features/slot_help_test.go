package features

import "testing"

func TestIsSlotHelpRequestRoutesHelpBeforeNumericBetParsing(t *testing.T) {
	if !isSlotHelpRequest("help 750") || !isSlotHelpRequest("help me 750") {
		t.Fatal("help command should be routed to the coin-request branch")
	}
	if isSlotHelpRequest("x2") || isSlotHelpRequest("750") {
		t.Fatal("normal slot options and numeric bids must remain spin arguments")
	}
}

func TestParseSlotHelpRequestAcceptsExplicitAmountSyntax(t *testing.T) {
	for _, raw := range []string{"help 750", "help me 750", "HELP 750"} {
		got, err := parseSlotHelpRequest(raw)
		if err != nil || got != 750 {
			t.Fatalf("parseSlotHelpRequest(%q) = %d, %v; want 750", raw, got, err)
		}
	}
}

func TestParseSlotHelpRequestRejectsMissingOrInvalidAmount(t *testing.T) {
	for _, raw := range []string{"help", "help me", "help 0", "help 1000001", "help me 10 extra", "500"} {
		if _, err := parseSlotHelpRequest(raw); err == nil {
			t.Fatalf("parseSlotHelpRequest(%q) should reject", raw)
		}
	}
}
