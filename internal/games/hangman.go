package games

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

const hangmanMaxWrong = 6

var hangmanStages = [hangmanMaxWrong + 1]string{"😊", "😐", "😰", "😨", "😱", "🥵", "💀"}

var hangmanWords = []struct{ word, hint string }{
	{"KUCING", "Hewan peliharaan"},
	{"GAJAH", "Hewan besar berbelalai"},
	{"KUPUKUPU", "Serangga bersayap indah"},
	{"BUAYA", "Reptil sungai"},
	{"MERAK", "Burung dengan ekor indah"},
	{"NASIGORENG", "Makanan khas Indonesia"},
	{"RENDANG", "Masakan Padang"},
	{"SATEAYAM", "Tusukan bambu + daging"},
	{"BAKSO", "Bola daging berkuah"},
	{"GADOGADO", "Salad siram kacang"},
	{"JAKARTA", "Ibu kota Indonesia"},
	{"SURABAYA", "Kota Pahlawan"},
	{"MALANG", "Kota Apel di Jawa Timur"},
	{"BANDUNG", "Kota Kembang"},
	{"YOGYAKARTA", "Kota Keraton"},
	{"BOROBUDUR", "Candi Buddha terbesar"},
	{"PRAMBANAN", "Candi Hindu di Jogja"},
	{"KOMODO", "Naga dari NTT"},
	{"RAFFLESIA", "Bunga terbesar di dunia"},
	{"PELANGI", "Fenomena setelah hujan"},
	{"GUNUNG", "Bumi yang menjulang"},
	{"PANTAI", "Pasir bertemu laut"},
	{"MATAHARI", "Bintang paling dekat"},
	{"BULAN", "Satelit alami bumi"},
	{"SEPATU", "Alas kaki"},
	{"PAYUNG", "Teman saat hujan"},
	{"KACAMATA", "Alat bantu penglihatan"},
	{"SEPEDA", "Kendaraan dua roda"},
	{"KERETA", "Transportasi di rel"},
	{"GITAR", "Alat musik dipetik"},
	{"ANGKLUNG", "Alat musik bambu Jawa Barat"},
	{"WAYANG", "Seni bayangan Jawa"},
	{"BATIK", "Kain bermotif warisan dunia"},
	{"GAMELAN", "Musik ensemble Jawa/Bali"},
	{"KETOPRAK", "Makanan + pertunjukan Jakarta"},
}

// Hangman is a cooperative word-guessing game: 1–6 players take turns
// guessing letters (or the whole word) with 6 shared lives.
type Hangman struct {
	word    string
	hint    string
	guessed map[rune]bool
	wrong   int
}

func NewHangman() Game { return &Hangman{} }

func (g *Hangman) ID() string   { return "hangman" }
func (g *Hangman) Name() string { return "Hangman Tebak Kata" }
func (g *Hangman) Description() string {
	return "Co-op tebak kata dengan nyawa ❤️ bersama & petunjuk kategori (1–6 pemain)"
}
func (g *Hangman) MinPlayers() int { return 1 }
func (g *Hangman) MaxPlayers() int { return 6 }

func (g *Hangman) Rules() string {
	return "Tebak kata rahasia *huruf per huruf* (atau langsung tebak seluruh katanya) secara bergiliran. " +
		"Semua pemain berbagi *6 nyawa ❤️* — huruf salah mengurangi nyawa. " +
		"Huruf yang sudah ditebak tidak boleh diulang. Ketik satu huruf (contoh: `A`) atau satu kata penuh."
}

func (g *Hangman) Start(players []Player) error {
	if len(players) < 1 || len(players) > 6 {
		return errors.New("Hangman needs 1–6 players")
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(len(hangmanWords))))
	idx := 0
	if err == nil {
		idx = int(n.Int64())
	}
	g.word = hangmanWords[idx].word
	g.hint = hangmanWords[idx].hint
	g.guessed = make(map[rune]bool)
	g.wrong = 0
	return nil
}

func (g *Hangman) HandleMove(playerIdx int, players []Player, input string) (MoveResult, error) {
	guess := strings.ToUpper(strings.TrimSpace(input))
	if guess == "" {
		return MoveResult{}, errors.New("ketik satu huruf (A–Z) atau tebak seluruh katanya")
	}
	for _, r := range guess {
		if r < 'A' || r > 'Z' {
			return MoveResult{}, errors.New("hanya huruf A–Z ya (satu huruf, atau satu kata tanpa spasi)")
		}
	}

	who := players[playerIdx].Label(playerIdx)

	if len(guess) == 1 {
		letter := rune(guess[0])
		if g.guessed[letter] {
			return MoveResult{}, fmt.Errorf("huruf *%c* sudah pernah ditebak — pilih huruf lain", letter)
		}
		g.guessed[letter] = true
		if strings.ContainsRune(g.word, letter) {
			count := strings.Count(g.word, string(letter))
			if g.solved() {
				return g.winResult(fmt.Sprintf("✅ *%s* menebak huruf *%c* — kata lengkap!", who, letter)), nil
			}
			return MoveResult{Summary: fmt.Sprintf("✅ *%s* menebak huruf *%c* — ada *%d*!", who, letter, count)}, nil
		}
		g.wrong++
		if g.wrong >= hangmanMaxWrong {
			return g.loseResult(fmt.Sprintf("❌ *%s* menebak huruf *%c* — tidak ada. Nyawa habis!", who, letter)), nil
		}
		return MoveResult{Summary: fmt.Sprintf("❌ *%s* menebak huruf *%c* — tidak ada. Sisa nyawa: %d ❤️", who, letter, hangmanMaxWrong-g.wrong)}, nil
	}

	// Whole-word guess.
	if guess == g.word {
		for _, r := range g.word {
			g.guessed[r] = true
		}
		return g.winResult(fmt.Sprintf("🎯 *%s* langsung menebak katanya: *%s*!", who, g.word)), nil
	}
	g.wrong++
	if g.wrong >= hangmanMaxWrong {
		return g.loseResult(fmt.Sprintf("❌ *%s* menebak kata *%s* — meleset. Nyawa habis!", who, guess)), nil
	}
	return MoveResult{Summary: fmt.Sprintf("❌ *%s* menebak kata *%s* — meleset! Sisa nyawa: %d ❤️", who, guess, hangmanMaxWrong-g.wrong)}, nil
}

func (g *Hangman) solved() bool {
	for _, r := range g.word {
		if !g.guessed[r] {
			return false
		}
	}
	return true
}

func (g *Hangman) winResult(summary string) MoveResult {
	lives := hangmanMaxWrong - g.wrong
	return MoveResult{
		Summary:       summary,
		Finished:      true,
		WinnerIdx:     -1,
		CustomOutcome: fmt.Sprintf("🎉 *TIM MENANG!* 🏆\n🔤 Katanya: *%s* (%s)\n❤️ Nyawa tersisa: %d — keren banget!", g.word, g.hint, lives),
	}
}

func (g *Hangman) loseResult(summary string) MoveResult {
	return MoveResult{
		Summary:       summary,
		Finished:      true,
		WinnerIdx:     -1,
		CustomOutcome: fmt.Sprintf("💀 *GAME OVER!* 💀\n🔤 Kata rahasianya: *%s* (%s)\nOjo nyerah — gawe room anyar maneh! 💪", g.word, g.hint),
	}
}

func (g *Hangman) RenderBoard(players []Player, currentTurnIdx int) string {
	var b strings.Builder
	b.WriteString("🔤 *HANGMAN — Tebak Kata*\n")
	b.WriteString(fmt.Sprintf("💡 Petunjuk: _%s_\n\n", g.hint))

	lives := hangmanMaxWrong - g.wrong
	b.WriteString(fmt.Sprintf("%s  %s%s  (%d/%d nyawa)\n\n",
		hangmanStages[g.wrong],
		strings.Repeat("❤️", lives),
		strings.Repeat("🖤", g.wrong),
		lives, hangmanMaxWrong))

	// Word tiles: revealed letters vs ⬜ blanks.
	var tiles []string
	for _, r := range g.word {
		if g.guessed[r] || g.wrong >= hangmanMaxWrong {
			tiles = append(tiles, string(r))
		} else {
			tiles = append(tiles, "⬜")
		}
	}
	b.WriteString("📝 " + strings.Join(tiles, " ") + "\n\n")

	var hit, miss []string
	for c := 'A'; c <= 'Z'; c++ {
		if !g.guessed[c] {
			continue
		}
		if strings.ContainsRune(g.word, c) {
			hit = append(hit, string(c))
		} else {
			miss = append(miss, string(c))
		}
	}
	if len(hit) > 0 {
		b.WriteString("✅ Tertebak: " + strings.Join(hit, " ") + "\n")
	}
	if len(miss) > 0 {
		b.WriteString("❌ Meleset: " + strings.Join(miss, " ") + "\n")
	}

	var remaining []string
	for c := 'A'; c <= 'Z'; c++ {
		if !g.guessed[c] {
			remaining = append(remaining, string(c))
		}
	}
	if len(remaining) > 0 {
		b.WriteString("\n🔠 Huruf tersisa:\n")
		for i := 0; i < len(remaining); i += 9 {
			end := i + 9
			if end > len(remaining) {
				end = len(remaining)
			}
			b.WriteString(strings.Join(remaining[i:end], " ") + "\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}
