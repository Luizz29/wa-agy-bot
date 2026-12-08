package games

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

// Mastermind is a 2-player deduction duel: each player gets a secret 4-digit
// number (unique digits, sent via DM) and takes turns cracking the other's.
type Mastermind struct {
	secrets [2]string
	guesses [2][]mmGuess
}

type mmGuess struct {
	guess string
	bulls int
	cows  int
}

func NewMastermind() Game { return &Mastermind{} }

func (g *Mastermind) ID() string   { return "mastermind" }
func (g *Mastermind) Name() string { return "Tebak Angka Mastermind" }
func (g *Mastermind) Description() string {
	return "Duel deduksi 2 pemain: bongkar angka rahasia lawan dengan petunjuk 🟩🟨⬛"
}
func (g *Mastermind) MinPlayers() int { return 2 }
func (g *Mastermind) MaxPlayers() int { return 2 }

func (g *Mastermind) Rules() string {
	return "Setiap pemain mendapat *angka rahasia 4 digit* (digit unik 0–9) lewat *DM pribadi*. " +
		"Bergiliran menebak angka lawan (contoh: `0987`). Petunjuk: " +
		"🟩 = digit & posisi benar, 🟨 = digit benar tapi posisi salah, ⬛ = digit tidak ada. " +
		"Pemain pertama yang mendapat *4 🟩* (membongkar angka lawan) menang! 🧠"
}

func randomSecret() string {
	digits := []byte("0123456789")
	for i := len(digits) - 1; i > 0; i-- {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		j := 0
		if err == nil {
			j = int(n.Int64())
		}
		digits[i], digits[j] = digits[j], digits[i]
	}
	return string(digits[:4])
}

func (g *Mastermind) Start(players []Player) error {
	if len(players) != 2 {
		return errors.New("Tebak Angka needs exactly 2 players")
	}
	g.secrets = [2]string{randomSecret(), randomSecret()}
	g.guesses = [2][]mmGuess{nil, nil}
	return nil
}

func mmFeedback(bulls, cows int) string {
	return strings.Repeat("🟩", bulls) + strings.Repeat("🟨", cows) + strings.Repeat("⬛", 4-bulls-cows)
}

func (g *Mastermind) HandleMove(playerIdx int, players []Player, input string) (MoveResult, error) {
	guess := strings.TrimSpace(input)
	if len(guess) != 4 {
		return MoveResult{}, errors.New("tebakan harus tepat *4 digit* (contoh: 0987)")
	}
	seen := map[byte]bool{}
	for i := 0; i < 4; i++ {
		c := guess[i]
		if c < '0' || c > '9' {
			return MoveResult{}, errors.New("hanya angka 0–9 ya (contoh: 0987)")
		}
		if seen[c] {
			return MoveResult{}, errors.New("digit tidak boleh kembar — 4 digit harus unik (contoh: 0987)")
		}
		seen[c] = true
	}
	if guess == g.secrets[playerIdx] {
		return MoveResult{}, errors.New("itu angka rahasiamu sendiri 😄 tebak angka *lawan*!")
	}

	opp := 1 - playerIdx
	target := g.secrets[opp]
	bulls, cows := 0, 0
	for i := 0; i < 4; i++ {
		if guess[i] == target[i] {
			bulls++
		} else if strings.IndexByte(target, guess[i]) >= 0 {
			cows++
		}
	}
	g.guesses[playerIdx] = append(g.guesses[playerIdx], mmGuess{guess: guess, bulls: bulls, cows: cows})

	who := players[playerIdx].Label(playerIdx)
	fb := mmFeedback(bulls, cows)
	if bulls == 4 {
		return MoveResult{
			Summary:  fmt.Sprintf("🎯 *%s* menebak *%s* → %s — BONGKAR!", who, guess, fb),
			Finished: true, WinnerIdx: playerIdx,
			CustomOutcome: fmt.Sprintf("🏆 *%s* membongkar angka rahasia lawan! 🧠\n🔓 Angka %s: *%s* | Angka %s: *%s*",
				who, players[0].Label(0), g.secrets[0], players[1].Label(1), g.secrets[1]),
		}, nil
	}
	return MoveResult{Summary: fmt.Sprintf("🎲 *%s* menebak *%s* → %s", who, guess, fb)}, nil
}

func (g *Mastermind) RenderBoard(players []Player, currentTurnIdx int) string {
	var b strings.Builder
	b.WriteString("🎯 *TEBAK ANGKA — Mastermind*\n")
	b.WriteString("🟩 digit & posisi benar | 🟨 digit benar, posisi salah | ⬛ tidak ada\n")

	for i := 0; i < 2; i++ {
		opp := 1 - i
		b.WriteString(fmt.Sprintf("\n👤 *%s* menebak angka %s:\n", players[i].Label(i), players[opp].Label(opp)))
		if len(g.guesses[i]) == 0 {
			b.WriteString("   _belum ada tebakan_\n")
			continue
		}
		for n, rec := range g.guesses[i] {
			b.WriteString(fmt.Sprintf("   %d. %s  %s\n", n+1, rec.guess, mmFeedback(rec.bulls, rec.cows)))
		}
	}

	if currentTurnIdx >= 0 && currentTurnIdx < len(players) {
		b.WriteString(fmt.Sprintf("\n🎲 Giliran *%s* — ketik 4 digit unik (contoh: 0987)", players[currentTurnIdx].Label(currentTurnIdx)))
	}
	return strings.TrimRight(b.String(), "\n")
}

// SecretStartMessages DMs each player their own secret number.
func (g *Mastermind) SecretStartMessages(players []Player) []OutboundMessage {
	var out []OutboundMessage
	for i, p := range players {
		if i > 1 {
			break
		}
		out = append(out, OutboundMessage{
			ChatID: p.ID,
			Text: fmt.Sprintf("🔐 *TEBAK ANGKA — angka rahasiamu:* *%s*\n\n"+
				"Lawan akan mencoba menebak angka ini — jangan kasih tahu siapa-siapa! 🤫\n"+
				"Di giliranmu, tebak angka lawan dengan 4 digit unik (contoh: `0987`).\n"+
				"Petunjuk: 🟩 digit & posisi benar, 🟨 digit benar posisi salah, ⬛ tidak ada.\n"+
				"Kembali ke chat room untuk melihat papan! 🎯", g.secrets[i]),
		})
	}
	return out
}
