package features

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"wa-agy-bot/internal/agy"
	"wa-agy-bot/internal/bot"
)

type activeQuiz struct {
	Question    string
	Options     [4]string
	Answer      string // "A", "B", "C", or "D"
	Explanation string
	ExpiresAt   time.Time
}

// RegisterAIExtras wires `!translate` (`!tr`), `!eli5` (`!explain`), `!roast`, `!hype`, and `!quiz`.
func RegisterAIExtras(r *bot.Router, bridge *agy.Bridge, social *SocialStore, prefix string) {
	var quizMu sync.Mutex
	quizzes := make(map[string]*activeQuiz) // chatKey -> activeQuiz

	// Live trigger: check if someone answers an active `!quiz` with A, B, C, or D!
	r.RegisterTrigger(func(ctx context.Context, ic *bot.IncomingContext) (bool, error) {
		guess := strings.ToUpper(strings.TrimSpace(ic.Text))
		if guess != "A" && guess != "B" && guess != "C" && guess != "D" {
			return false, nil
		}

		quizMu.Lock()
		q, ok := quizzes[ic.ChatKey]
		if !ok || time.Now().After(q.ExpiresAt) {
			delete(quizzes, ic.ChatKey)
			quizMu.Unlock()
			return false, nil
		}

		if guess != q.Answer {
			quizMu.Unlock()
			_ = ic.React(ctx, "❌")
			return true, nil
		}

		// Correct answer! Claim the quiz win!
		delete(quizzes, ic.ChatKey)
		quizMu.Unlock()

		_ = ic.React(ctx, "🏆")
		prof := social.AddReward(ic.SenderJID.String(), ic.SenderName, 75, 50, true)
		return true, ic.Reply(ctx, fmt.Sprintf(
			"🎉 *CORRECT!* *%s* answered *%s* first!\n\n"+
				"💡 *Explanation:* %s\n"+
				"🏅 *Reward:* +75 XP & +50 Coins (Total: `%d XP` | `🪙 %d`)",
			ic.SenderName,
			q.Answer,
			q.Explanation,
			prof.XP,
			prof.Coins,
		))
	})

	// 9. !translate <lang> [text] (or swipe-reply to any message!)
	r.RegisterCommand(bot.Command{
		Name:        "translate",
		Aliases:     []string{"tr", "terjemah"},
		Category:    "🤖 Antigravity AI (agy)",
		Usage:       fmt.Sprintf("%stranslate <lang> [text] (or reply to a message)", prefix),
		Description: "Translate any text or quoted message into another language",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			if len(ic.Args) == 0 {
				return ic.Reply(ctx, fmt.Sprintf(
					"Usage:\n• `%str english besok rapat jam 10 pagi`\n• Or swipe-reply `%str indonesia` to any message!",
					prefix, prefix,
				))
			}
			targetLang := ic.Args[0]
			sourceText := strings.TrimSpace(strings.TrimPrefix(ic.RawArgs, ic.Args[0]))
			if sourceText == "" {
				sourceText = strings.TrimSpace(bot.ExtractText(bot.ExtractQuotedMessage(ic.Event.Message)))
			}
			if sourceText == "" {
				return ic.Reply(ctx, "⚠️ Provide text after the language name, or swipe-reply to a text message!")
			}

			_ = ic.React(ctx, "🌐")
			return ic.Client.WithTyping(ctx, ic.Event.Info.Chat, func() error {
				prompt := fmt.Sprintf(
					"Translate the following text naturally and accurately into %s. "+
						"Output ONLY the translation (plus brief pronunciation/romaji only if non-Latin script):\n\n%s",
					targetLang, sourceText,
				)
				ans, err := bridge.Ask(ctx, "tr:"+ic.SenderJID.String(), ic.SenderName, prompt)
				if err != nil {
					return err
				}
				return ic.Reply(ctx, fmt.Sprintf("🌐 *Translation (%s):*\n%s", strings.Title(strings.ToLower(targetLang)), ans))
			})
		},
	})

	// 10. !eli5 [topic] (supports text, quoted message, or attached image!)
	r.RegisterCommand(bot.Command{
		Name:        "eli5",
		Aliases:     []string{"explain", "jelaskan"},
		Category:    "🤖 Antigravity AI (agy)",
		Usage:       fmt.Sprintf("%seli5 <topic> (or reply to a message/image)", prefix),
		Description: "Explain complex topics, code, or images in simple everyday terms",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			subject := strings.TrimSpace(ic.RawArgs)
			if subject == "" {
				subject = strings.TrimSpace(bot.ExtractText(bot.ExtractQuotedMessage(ic.Event.Message)))
			}
			hasMedia := bot.HasMediaOrQuotedMedia(ic.Event.Message)
			if subject == "" && !hasMedia {
				return ic.Reply(ctx, fmt.Sprintf("Usage: `%seli5 Docker vs Virtual Machine` (or swipe-reply `%seli5` to a message/image)", prefix, prefix))
			}
			_ = ic.React(ctx, "💡")
			prompt := fmt.Sprintf(
				"Explain the following clearly, simply, and engagingly (like explaining to a smart beginner, using concrete analogies and short bullet points, in the same language as the user's request):\n\n%s",
				subject,
			)
			r.ForwardToAgy(ctx, ic, prompt)
			return nil
		},
	})

	// 11a. !roast [target / reply]
	r.RegisterCommand(bot.Command{
		Name:        "roast",
		Category:    "🤖 Antigravity AI (agy)",
		Usage:       fmt.Sprintf("%sroast <topic or @friend> (or reply to their message)", prefix),
		Description: "Generate a witty, playful comedy roast",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			target := strings.TrimSpace(ic.RawArgs)
			quoted := strings.TrimSpace(bot.ExtractText(bot.ExtractQuotedMessage(ic.Event.Message)))
			if target == "" && quoted == "" {
				return ic.Reply(ctx, fmt.Sprintf("Usage: `%sroast programmer yang suka push langsung ke main` (or swipe-reply `%sroast` to a friend's message!)", prefix, prefix))
			}
			_ = ic.React(ctx, "🔥")
			return ic.Client.WithTyping(ctx, ic.Event.Info.Chat, func() error {
				prompt := fmt.Sprintf(
					"Write a short, clever, lighthearted, funny comedy roast (keep it friendly, playful, PG-13, never hateful or cruel, in the same language as the input) about:\nTarget: %s\nQuoted message: %s",
					target, quoted,
				)
				ans, err := bridge.Ask(ctx, "roast:"+ic.SenderJID.String(), ic.SenderName, prompt)
				if err != nil {
					return err
				}
				return ic.Reply(ctx, "🔥 "+ans)
			})
		},
	})

	// 11b. !hype [target / reply]
	r.RegisterCommand(bot.Command{
		Name:        "hype",
		Aliases:     []string{"compliment", "puji"},
		Category:    "🤖 Antigravity AI (agy)",
		Usage:       fmt.Sprintf("%shype <name/topic> (or reply to a message)", prefix),
		Description: "Send an over-the-top wholesome hype & compliment boost",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			target := strings.TrimSpace(ic.RawArgs)
			quoted := strings.TrimSpace(bot.ExtractText(bot.ExtractQuotedMessage(ic.Event.Message)))
			if target == "" && quoted == "" {
				target = ic.SenderName
			}
			_ = ic.React(ctx, "🌟")
			return ic.Client.WithTyping(ctx, ic.Event.Info.Chat, func() error {
				prompt := fmt.Sprintf(
					"Write an energetic, funny, wholesome hype-up compliment (3-4 sentences, matching the language of the input) for:\nTarget: %s\nContext: %s",
					target, quoted,
				)
				ans, err := bridge.Ask(ctx, "hype:"+ic.SenderJID.String(), ic.SenderName, prompt)
				if err != nil {
					return err
				}
				return ic.Reply(ctx, "🌟 "+ans)
			})
		},
	})

	// 12. !quiz [topic] — Interactive AI Trivia Challenge!
	r.RegisterCommand(bot.Command{
		Name:        "quiz",
		Aliases:     []string{"trivia", "kuis"},
		Category:    "🏆 XP, Fun & Mini-Games",
		Usage:       fmt.Sprintf("%squiz [topic]", prefix),
		Description: "Start a live A/B/C/D trivia round — first right answer wins +75 XP & +50 Coins!",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			topic := strings.TrimSpace(ic.RawArgs)
			if topic == "" {
				topic = "pengetahuan umum, sains, budaya pop, atau teknologi (Bahasa Indonesia)"
			}
			_ = ic.React(ctx, "🧠")
			return ic.Client.WithTyping(ctx, ic.Event.Info.Chat, func() error {
				prompt := fmt.Sprintf(
					"Generate 1 fun multiple-choice trivia question about: %q. "+
						"Respond with ONLY raw JSON (no markdown fences) in this exact schema: "+
						`{"question":"...","options":["choice A","choice B","choice C","choice D"],"answer":"A","explanation":"..."}`,
					topic,
				)
				raw, err := bridge.Ask(ctx, "quiz:"+ic.ChatKey, ic.SenderName, prompt)
				if err != nil {
					return err
				}
				parsed, err := parseQuizJSON(raw)
				if err != nil {
					return fmt.Errorf("generate quiz failed: %w", err)
				}
				parsed.ExpiresAt = time.Now().Add(3 * time.Minute)

				quizMu.Lock()
				quizzes[ic.ChatKey] = parsed
				quizMu.Unlock()

				return ic.Reply(ctx, fmt.Sprintf(
					"🧠 *Trivia Challenge!* _(3 min — First right answer wins +75 XP & +50 Coins!)_\n\n"+
						"❓ *%s*\n\n"+
						"*A.* %s\n"+
						"*B.* %s\n"+
						"*C.* %s\n"+
						"*D.* %s\n\n"+
						"_Reply with just `A`, `B`, `C`, or `D`!_",
					parsed.Question,
					parsed.Options[0],
					parsed.Options[1],
					parsed.Options[2],
					parsed.Options[3],
				))
			})
		},
	})
}

func parseQuizJSON(raw string) (*activeQuiz, error) {
	trimmed := strings.TrimSpace(raw)
	s := strings.IndexByte(trimmed, '{')
	e := strings.LastIndexByte(trimmed, '}')
	if s >= 0 && e > s {
		trimmed = trimmed[s : e+1]
	}
	var payload struct {
		Question    string   `json:"question"`
		Options     []string `json:"options"`
		Answer      string   `json:"answer"`
		Explanation string   `json:"explanation"`
	}
	if err := json.Unmarshal([]byte(trimmed), &payload); err != nil {
		return nil, err
	}
	ans := strings.ToUpper(strings.TrimSpace(payload.Answer))
	if len(payload.Options) < 4 || (ans != "A" && ans != "B" && ans != "C" && ans != "D") {
		return nil, fmt.Errorf("invalid quiz options/answer")
	}
	q := &activeQuiz{
		Question:    strings.TrimSpace(payload.Question),
		Answer:      ans,
		Explanation: strings.TrimSpace(payload.Explanation),
	}
	for i := 0; i < 4; i++ {
		q.Options[i] = strings.TrimSpace(payload.Options[i])
	}
	return q, nil
}
