package features

import (
	"context"
	"fmt"
	"log"
	"strings"

	"wa-agy-bot/internal/bot"
	"wa-agy-bot/internal/games"
)

// RegisterGameFeatures wires multiplayer lobby & turn commands (`!game`, `!move`) into the router.
func RegisterGameFeatures(r *bot.Router, mgr *games.Manager, prefix string) {
	broadcast := func(ctx context.Context, client *bot.Client, msgs []games.OutboundMessage) {
		for _, m := range msgs {
			if err := client.SendTextJIDString(ctx, m.ChatID, m.Text); err != nil {
				log.Printf("[Game] failed sending to %s: %v", m.ChatID, err)
			}
		}
	}

	r.RegisterCommand(bot.Command{
		Name:        "game",
		Aliases:     []string{"games", "g"},
		Category:    "🎮 Multiplayer Games",
		Usage:       fmt.Sprintf("%sgame <list | create <id> | join [CODE] | start | board | leave | stop>", prefix),
		Description: "Create, join, and manage turn-based multiplayer games (Group or Cross-DM!)",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			if len(ic.Args) == 0 || strings.EqualFold(ic.Args[0], "list") || strings.EqualFold(ic.Args[0], "help") {
				return ic.Reply(ctx, mgr.ListGamesText())
			}

			player := games.Player{
				ID:     ic.SenderJID.String(),
				Name:   ic.SenderName,
				ChatID: ic.Event.Info.Chat.ToNonAD().String(),
			}
			isGroup := ic.Event.Info.IsGroup
			sub := strings.ToLower(ic.Args[0])

			switch sub {
			case "create", "new", "host":
				if len(ic.Args) < 2 {
					return ic.Reply(ctx, fmt.Sprintf("Specify a game ID! Example: `%sgame create ttt`\n\n%s", prefix, mgr.ListGamesText()))
				}
				msgs, err := mgr.CreateRoom(ic.Args[1], player, isGroup)
				if err != nil {
					return ic.Reply(ctx, fmt.Sprintf("⚠️ %v", err))
				}
				broadcast(ctx, ic.Client, msgs)
				return nil

			case "join", "j":
				code := ""
				if len(ic.Args) >= 2 {
					code = ic.Args[1]
				}
				msgs, err := mgr.JoinRoom(code, player, isGroup)
				if err != nil {
					return ic.Reply(ctx, fmt.Sprintf("⚠️ %v", err))
				}
				broadcast(ctx, ic.Client, msgs)
				return nil

			case "start", "begin":
				msgs, err := mgr.StartRoom(player.ID)
				if err != nil {
					return ic.Reply(ctx, fmt.Sprintf("⚠️ %v", err))
				}
				broadcast(ctx, ic.Client, msgs)
				return nil

			case "board", "status", "turn":
				status, err := mgr.BoardStatus(player.ID, player.ChatID)
				if err != nil {
					return ic.Reply(ctx, fmt.Sprintf("⚠️ %v", err))
				}
				return ic.Reply(ctx, status)

			case "leave", "forfeit", "quit":
				msgs, err := mgr.LeaveOrStop(player.ID, player.ChatID, false)
				if err != nil {
					return ic.Reply(ctx, fmt.Sprintf("⚠️ %v", err))
				}
				broadcast(ctx, ic.Client, msgs)
				return nil

			case "stop", "end", "cancel":
				msgs, err := mgr.LeaveOrStop(player.ID, player.ChatID, true)
				if err != nil {
					return ic.Reply(ctx, fmt.Sprintf("⚠️ %v", err))
				}
				broadcast(ctx, ic.Client, msgs)
				return nil

			default:
				return ic.Reply(ctx, fmt.Sprintf("Unknown subcommand `%s`.\n\n%s", sub, mgr.ListGamesText()))
			}
		},
	})

	r.RegisterCommand(bot.Command{
		Name:        "move",
		Aliases:     []string{"m", "play"},
		Category:    "🎮 Multiplayer Games",
		Usage:       fmt.Sprintf("%smove <input>", prefix),
		Description: "Play your turn in an active multiplayer game",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			if strings.TrimSpace(ic.RawArgs) == "" {
				return ic.Reply(ctx, fmt.Sprintf("Usage: `%smove <your move>` (or simply type your move directly when it's your turn!)", prefix))
			}
			msgs, err := mgr.PlayMove(ic.SenderJID.String(), ic.RawArgs)
			if err != nil {
				return ic.Reply(ctx, fmt.Sprintf("⚠️ %v", err))
			}
			broadcast(ctx, ic.Client, msgs)
			return nil
		},
	})
}
