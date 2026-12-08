package games

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
)

type emojiPuzzle struct {
	emojis   string
	answer   string
	aliases  []string
	category string
	clue     string
}

var emojiBank = []emojiPuzzle{
	{"🚢 🧊 💔", "TITANIC", []string{"titanic"}, "Film", "Kapal mewah tenggelam, kisah cinta tragis"},
	{"🦁 👑", "THE LION KING", []string{"lionking", "thelionking", "rajasinga"}, "Film", "Simba kehilangan ayahnya"},
	{"🕷️ 🧑 🕸️", "SPIDERMAN", []string{"spiderman", "spiderman"}, "Film", "Kekuatan besar = tanggung jawab besar"},
	{"❄️ 👸 ⛄", "FROZEN", []string{"frozen"}, "Film", "Let it go~"},
	{"🐠 🔍 🌊", "FINDING NEMO", []string{"findingnemo", "carinemo"}, "Film", "Ayah ikan mencari anaknya"},
	{"🧙 ⚡ 👓", "HARRY POTTER", []string{"harrypotter"}, "Film", "Penyihir berbekas luka petir"},
	{"🐼 🥋", "KUNG FU PANDA", []string{"kungfupanda"}, "Film", "Po si panda pendekar"},
	{"🦇 🌃 🃏", "BATMAN", []string{"batman"}, "Film", "Kelelawar penjaga Gotham"},
	{"🍚 🍳 🔥", "NASI GORENG", []string{"nasigoreng", "nasgor"}, "Makanan", "Sarapan sejuta umat"},
	{"🍢 🥜 🌶️", "SATE", []string{"sate", "satai"}, "Makanan", "Ditusuk, dibakar, disiram kacang"},
	{"🍲 ⚪ 🥬", "BAKSO", []string{"bakso", "baso"}, "Makanan", "Bola daging berkuah"},
	{"🥩 🌶️ 🥥", "RENDANG", []string{"rendang"}, "Makanan", "Masakan Padang, dimasak berjam-jam"},
	{"🏝️ 🌺 🙏", "BALI", []string{"bali"}, "Tempat", "Pulau Dewata"},
	{"🗼 🥐 🎨", "PARIS", []string{"paris"}, "Tempat", "Kota cinta + menara besi"},
	{"🐫 🏜️ 🔺", "MESIR", []string{"mesir", "piramida", "pyramid"}, "Tempat", "Sungai Nil + firaun"},
	{"🌧️ ☀️ 🌈", "PELANGI", []string{"pelangi"}, "Benda", "Tujuh warna setelah hujan"},
	{"👰 🤵 💍", "PERNIKAHAN", []string{"pernikahan", "nikah", "kawin", "wedding"}, "Acara", "Janji sehidup semati"},
	{"🎂 🕯️ 🎉", "ULANG TAHUN", []string{"ulangtahun", "ultah", "happybirthday"}, "Acara", "Tiup lilin + potong kue"},
	{"⚽ 🥅 🏆", "SEPAK BOLA", []string{"sepakbola", "football", "soccer"}, "Olahraga", "22 orang mengejar satu bola"},
	{"🏸 🥇", "BADMINTON", []string{"badminton", "bulutangkis"}, "Olahraga", "Raket + kok, Indonesia jago"},
}

const emojiQuizRounds = 5

// EmojiQuiz is a turn-based emoji puzzle quiz: 2–8 players, 5 rounds,
// +10 points per correct answer, clue revealed after 2 misses.
type EmojiQuiz struct {
	puzzles        []emojiPuzzle
	totalRounds    int
	currentQ       int
	wrongOnCurrent int
	scores         []int
}

func NewEmojiQuiz() Game { return &EmojiQuiz{} }

func (g *EmojiQuiz) ID() string   { return "emojiquiz" }
func (g *EmojiQuiz) Name() string { return "Tebak Emoji" }
func (g *EmojiQuiz) Description() string {
	return "Kuis tebak arti emoji (film/makanan/tempat) + papan skor 🏆 (2–8 pemain)"
}
func (g *EmojiQuiz) MinPlayers() int { return 2 }
func (g *EmojiQuiz) MaxPlayers() int { return 8 }

func (g *EmojiQuiz) Rules() string {
	return "Tebak arti rangkaian emoji secara bergiliran (film, makanan, tempat, dll). " +
		"Jawaban benar *+10 poin* 🎉; salah → giliran pindah, soal tetap. " +
		"Setelah *2 jawaban salah*, petunjuk tambahan muncul 💡. " +
		"Ada *5 soal* per room — skor tertinggi menang! " +
		"Jawaban lebih dari satu kata: pakai `!move <jawaban>`. Ketik `pass` untuk melewati soal."
}

// normalizeAnswer lowercases and strips everything except a-z0-9.
func normalizeAnswer(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (g *EmojiQuiz) Start(players []Player) error {
	if len(players) < 2 || len(players) > 8 {
		return errors.New("Tebak Emoji needs 2–8 players")
	}
	idx := make([]int, len(emojiBank))
	for i := range idx {
		idx[i] = i
	}
	for i := len(idx) - 1; i > 0; i-- {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		j := 0
		if err == nil {
			j = int(n.Int64())
		}
		idx[i], idx[j] = idx[j], idx[i]
	}
	rounds := emojiQuizRounds
	if rounds > len(idx) {
		rounds = len(idx)
	}
	g.puzzles = make([]emojiPuzzle, rounds)
	for i := 0; i < rounds; i++ {
		g.puzzles[i] = emojiBank[idx[i]]
	}
	g.totalRounds = rounds
	g.currentQ = 0
	g.wrongOnCurrent = 0
	g.scores = make([]int, len(players))
	return nil
}

func (g *EmojiQuiz) matchesCurrent(input string) bool {
	norm := normalizeAnswer(input)
	if norm == "" {
		return false
	}
	p := g.puzzles[g.currentQ]
	if norm == normalizeAnswer(p.answer) {
		return true
	}
	for _, a := range p.aliases {
		if norm == normalizeAnswer(a) {
			return true
		}
	}
	return false
}

// advance moves to the next puzzle, finishing the quiz after the last one.
func (g *EmojiQuiz) advance(players []Player) MoveResult {
	g.currentQ++
	g.wrongOnCurrent = 0
	if g.currentQ < g.totalRounds {
		return MoveResult{}
	}
	best, bestIdx, tie := -1, -1, false
	for i, s := range g.scores {
		if s > best {
			best, bestIdx, tie = s, i, false
		} else if s == best {
			tie = true
		}
	}
	winner := bestIdx
	if tie {
		winner = -1
	}
	outcome := "🏁 *KUIS SELESAI!*\n\n" + g.scoreboard(players)
	if winner >= 0 {
		outcome += fmt.Sprintf("\n\n🏆 *%s* juara dengan %d poin! 🎉", players[winner].Label(winner), best)
	} else {
		outcome += "\n\n🤝 *SERI!* Semua imbang — rematch yok! 🔥"
	}
	return MoveResult{Finished: true, WinnerIdx: winner, CustomOutcome: outcome}
}

func (g *EmojiQuiz) HandleMove(playerIdx int, players []Player, input string) (MoveResult, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return MoveResult{}, errors.New("ketik jawabanmu, atau `pass` untuk melewati soal")
	}
	if g.currentQ >= g.totalRounds {
		return MoveResult{}, errors.New("kuis sudah selesai")
	}
	who := players[playerIdx].Label(playerIdx)
	p := g.puzzles[g.currentQ]

	switch strings.ToLower(trimmed) {
	case "pass", "lewat", "skip":
		res := g.advance(players)
		res.Summary = fmt.Sprintf("⏭️ *%s* melewati soal — jawabannya: *%s* %s", who, p.answer, p.emojis)
		return res, nil
	}

	if g.matchesCurrent(trimmed) {
		g.scores[playerIdx] += 10
		res := g.advance(players)
		res.Summary = fmt.Sprintf("✅ *%s* benar! *+10 poin* 🎉 — jawaban: *%s* %s", who, p.answer, p.emojis)
		return res, nil
	}

	g.wrongOnCurrent++
	return MoveResult{Summary: fmt.Sprintf("❌ *%s* salah! Giliran pindah ke pemain berikutnya…", who)}, nil
}

func (g *EmojiQuiz) scoreboard(players []Player) string {
	order := make([]int, len(players))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return g.scores[order[a]] > g.scores[order[b]] })
	medals := []string{"🥇", "🥈", "🥉"}
	var b strings.Builder
	b.WriteString("🏆 *Papan Skor:*\n")
	for rank, i := range order {
		medal := "▪️"
		if rank < len(medals) {
			medal = medals[rank]
		}
		b.WriteString(fmt.Sprintf("%s %s — *%d* poin\n", medal, players[i].Label(i), g.scores[i]))
	}
	return strings.TrimRight(b.String(), "\n")
}

func (g *EmojiQuiz) RenderBoard(players []Player, currentTurnIdx int) string {
	var b strings.Builder
	b.WriteString("🧩 *TEBAK EMOJI*\n")
	if g.currentQ >= g.totalRounds {
		b.WriteString("🏁 Kuis selesai!\n\n")
		b.WriteString(g.scoreboard(players))
		return b.String()
	}
	p := g.puzzles[g.currentQ]
	b.WriteString(fmt.Sprintf("Soal *%d/%d*\n\n", g.currentQ+1, g.totalRounds))
	b.WriteString(p.emojis + "\n")
	b.WriteString(fmt.Sprintf("🏷️ Kategori: *%s*\n", p.category))
	if g.wrongOnCurrent >= 2 {
		b.WriteString(fmt.Sprintf("💡 Petunjuk: _%s_\n", p.clue))
	}
	b.WriteString("\n" + g.scoreboard(players) + "\n")
	if currentTurnIdx >= 0 && currentTurnIdx < len(players) {
		b.WriteString(fmt.Sprintf("\n🎲 Giliran *%s* — ketik jawaban (pakai `!move` jika lebih dari satu kata)", players[currentTurnIdx].Label(currentTurnIdx)))
	}
	return strings.TrimRight(b.String(), "\n")
}
