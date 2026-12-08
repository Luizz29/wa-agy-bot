package games

import (
	"regexp"
	"strings"
	"testing"
)

var roomCodeRe = regexp.MustCompile(`Room:\s*\*([A-Z0-9]{4})\*`)

func extractCode(t *testing.T, text string) string {
	t.Helper()
	m := roomCodeRe.FindStringSubmatch(text)
	if len(m) < 2 {
		t.Fatalf("could not extract room code from: %s", text)
	}
	return m[1]
}

func TestCrossDMTicTacToeTurnsAndBroadcast(t *testing.T) {
	mgr := NewManager("!")
	p1 := Player{ID: "p1@s.whatsapp.net", Name: "Alice", ChatID: "p1@s.whatsapp.net"}
	p2 := Player{ID: "p2@s.whatsapp.net", Name: "Bob", ChatID: "p2@s.whatsapp.net"}

	// Alice creates room in her private DM
	msgs, err := mgr.CreateRoom("ttt", p1, false)
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	if len(msgs) != 1 || msgs[0].ChatID != p1.ChatID {
		t.Fatalf("expected 1 message to Alice's DM, got %+v", msgs)
	}
	code := extractCode(t, msgs[0].Text)

	// Bob joins from HIS private DM using the room code -> 2p game auto-starts and broadcasts to BOTH DMs!
	msgs, err = mgr.JoinRoom(code, p2, false)
	if err != nil {
		t.Fatalf("JoinRoom: %v", err)
	}
	if len(msgs) != 2 {
		t.Fatalf("expected broadcast to both Alice and Bob DMs (2 chats), got %d", len(msgs))
	}

	// Bob tries to move out of turn -> rejected!
	if _, err := mgr.PlayMove(p2.ID, "5"); err == nil {
		t.Fatal("expected error when Player 2 plays on Player 1's turn")
	}

	// Winning sequence for Player 1 (Alice): 1 -> (Bob 4) -> 2 -> (Bob 5) -> 3
	steps := []struct {
		player string
		move   string
	}{
		{p1.ID, "1"},
		{p2.ID, "4"},
		{p1.ID, "2"},
		{p2.ID, "5"},
		{p1.ID, "3"},
	}

	for i, s := range steps {
		out, err := mgr.PlayMove(s.player, s.move)
		if err != nil {
			t.Fatalf("step %d (%s -> %s) failed: %v", i, s.player, s.move, err)
		}
		if len(out) != 2 {
			t.Fatalf("step %d expected 2 broadcast DMs, got %d", i, len(out))
		}
		if i == len(steps)-1 && !strings.Contains(out[0].Text, "Winner:") {
			t.Fatalf("expected final message to declare winner, got:\n%s", out[0].Text)
		}
	}

	if mgr.IsPlayerInActiveRoom(p1.ID) || mgr.IsPlayerInActiveRoom(p2.ID) {
		t.Fatal("expected room cleanup after match ended")
	}
}

func TestThreePlayerWordChainTurnRotation(t *testing.T) {
	mgr := NewManager("!")
	groupJID := "120363001@g.us"
	p1 := Player{ID: "u1@s.whatsapp.net", Name: "P1", ChatID: groupJID}
	p2 := Player{ID: "u2@s.whatsapp.net", Name: "P2", ChatID: groupJID}
	p3 := Player{ID: "u3@s.whatsapp.net", Name: "P3", ChatID: groupJID}

	if _, err := mgr.CreateRoom("wordchain", p1, true); err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	// Group members join without needing room code!
	if _, err := mgr.JoinRoom("", p2, true); err != nil {
		t.Fatalf("JoinRoom p2: %v", err)
	}
	if _, err := mgr.JoinRoom("", p3, true); err != nil {
		t.Fatalf("JoinRoom p3: %v", err)
	}
	if _, err := mgr.StartRoom(p1.ID); err != nil {
		t.Fatalf("StartRoom: %v", err)
	}

	// Turn 1: P1 plays "apple" -> ends with E
	out, err := mgr.PlayMove(p1.ID, "apple")
	if err != nil {
		t.Fatalf("P1 move: %v", err)
	}
	if len(out) != 1 || out[0].ChatID != groupJID {
		t.Fatalf("expected single group message, got %+v", out)
	}

	// Turn 2: P3 tries to jump ahead of P2 -> rejected!
	if _, err := mgr.PlayMove(p3.ID, "elephant"); err == nil {
		t.Fatal("expected P3 out-of-turn move to fail")
	}

	// Turn 2: P2 plays wrong starting letter -> rejected, still P2's turn!
	if _, err := mgr.PlayMove(p2.ID, "banana"); err == nil {
		t.Fatal("expected wrong starting letter to fail")
	}

	// Turn 2: P2 plays "eagle" -> ends with E -> advances to P3!
	if _, err := mgr.PlayMove(p2.ID, "eagle"); err != nil {
		t.Fatalf("P2 valid move: %v", err)
	}

	// Turn 3: P3 surrenders -> eliminated -> wraps back to P1!
	if _, err := mgr.PlayMove(p3.ID, "surrender"); err != nil {
		t.Fatalf("P3 surrender: %v", err)
	}

	// Turn 4: P1 plays "energy" -> advances to P2 (skipping eliminated P3!)
	if _, err := mgr.PlayMove(p1.ID, "energy"); err != nil {
		t.Fatalf("P1 turn after P3 elimination: %v", err)
	}

	// Turn 5: P2 surrenders -> P1 is last player standing and wins!
	out, err = mgr.PlayMove(p2.ID, "surrender")
	if err != nil {
		t.Fatalf("P2 surrender: %v", err)
	}
	if !strings.Contains(out[0].Text, "*Winner:* Player 1 (P1)") {
		t.Fatalf("expected P1 to win as last survivor, got:\n%s", out[0].Text)
	}
}

func TestConnectFourVerticalWin(t *testing.T) {
	c4 := NewConnectFour()
	players := []Player{{ID: "1", Name: "A"}, {ID: "2", Name: "B"}}
	if err := c4.Start(players); err != nil {
		t.Fatal(err)
	}
	for round := 0; round < 3; round++ {
		if _, err := c4.HandleMove(0, players, "1"); err != nil {
			t.Fatal(err)
		}
		if _, err := c4.HandleMove(1, players, "2"); err != nil {
			t.Fatal(err)
		}
	}
	res, err := c4.HandleMove(0, players, "1")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Finished || res.WinnerIdx != 0 {
		t.Fatalf("expected Player 1 vertical Connect-4 win, got %+v", res)
	}
}

func TestNumberBombElimination(t *testing.T) {
	nb := &NumberBomb{
		randFn: func(min, max int) int { return 42 },
	}
	players := []Player{{ID: "1", Name: "A"}, {ID: "2", Name: "B"}}
	if err := nb.Start(players); err != nil {
		t.Fatal(err)
	}
	// Player 1 picks 20 -> safe range becomes 21..100
	res, err := nb.HandleMove(0, players, "20")
	if err != nil || res.EliminateCurrent {
		t.Fatalf("unexpected P1 result: %+v, %v", res, err)
	}
	// Player 2 tries 15 (outside narrowed range) -> rejected
	if _, err := nb.HandleMove(1, players, "15"); err == nil {
		t.Fatal("expected out-of-range guess to fail")
	}
	// Player 2 hits bomb 42 -> eliminated!
	res, err = nb.HandleMove(1, players, "42")
	if err != nil || !res.EliminateCurrent {
		t.Fatalf("expected bomb hit to eliminate P2, got %+v, %v", res, err)
	}
}

func TestUndercoverSecretDMsAndCiviliansWin(t *testing.T) {
	mgr := NewManager("!")
	// Register deterministic undercover where player index 1 is always Undercover
	mgr.RegisterGame(func() Game {
		return &Undercover{
			randFn: func(min, max int) int {
				if max >= 2 && max < 9 {
					return 1 // Player 2 (index 1) is the Undercover!
				}
				return 0 // Pair 0 ("Nasi Goreng" vs "Mie Goreng")
			},
		}
	})

	groupJID := "120363999@g.us"
	p1 := Player{ID: "u1@s.whatsapp.net", Name: "Alice", ChatID: groupJID}
	p2 := Player{ID: "u2@s.whatsapp.net", Name: "Bob", ChatID: groupJID}
	p3 := Player{ID: "u3@s.whatsapp.net", Name: "Charlie", ChatID: groupJID}

	if _, err := mgr.CreateRoom("undercover", p1, true); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.JoinRoom("", p2, true); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.JoinRoom("", p3, true); err != nil {
		t.Fatal(err)
	}

	startMsgs, err := mgr.StartRoom(p1.ID)
	if err != nil {
		t.Fatalf("StartRoom failed: %v", err)
	}
	// Expect 1 group broadcast + 3 private secret DMs = 4 outbound messages!
	if len(startMsgs) != 4 {
		t.Fatalf("expected 4 start messages (1 group + 3 secret DMs), got %d", len(startMsgs))
	}
	if !strings.Contains(startMsgs[1].Text, "Nasi Goreng") || !strings.Contains(startMsgs[2].Text, "Mie Goreng") {
		t.Fatalf("expected Civilian/Undercover words in private DMs, got:\nP1: %s\nP2: %s", startMsgs[1].Text, startMsgs[2].Text)
	}

	// Phase 1: Clues in turn order (P1 -> P2 -> P3)
	if _, err := mgr.PlayMove(p1.ID, "makanan malam favorit pakai kecap"); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.PlayMove(p2.ID, "panjang kenyal pakai bumbu"); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.PlayMove(p3.ID, "dimasak di wajan pakai telur"); err != nil {
		t.Fatal(err)
	}

	// Phase 2: Votes in turn order (P1 votes 2, P2 votes 1, P3 votes 2 -> Bob caught!)
	if _, err := mgr.PlayMove(p1.ID, "2"); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.PlayMove(p2.ID, "1"); err != nil {
		t.Fatal(err)
	}
	finalMsgs, err := mgr.PlayMove(p3.ID, "2")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(finalMsgs[0].Text, "CIVILIANS WIN") {
		t.Fatalf("expected CIVILIANS WIN in outcome, got:\n%s", finalMsgs[0].Text)
	}
}
