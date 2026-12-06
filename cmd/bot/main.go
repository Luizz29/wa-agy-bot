package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"wa-agy-bot/internal/agy"
	"wa-agy-bot/internal/bot"
	"wa-agy-bot/internal/config"
	"wa-agy-bot/internal/features"
	"wa-agy-bot/internal/games"
	"wa-agy-bot/internal/moderation"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := config.Load()

	// 1. Initialize Antigravity (`agy`) CLI bridge & state store
	agyBridge, err := agy.NewBridge(cfg)
	if err != nil {
		log.Fatalf("Failed to initialize Antigravity bridge: %v", err)
	}

	// 2. Initialize Multiplayer Turn-Based Game Manager
	gameMgr := games.NewManager(cfg.CommandPrefix)
	// Want to add your own custom game? Register it right here:
	// gameMgr.RegisterGame(mygame.NewCustomGame)

	// 3. Initialize Group Moderation, Productivity & Social Stores
	banStore, err := moderation.NewStore(filepath.Join(cfg.DataDir, "group_bans.json"))
	if err != nil {
		log.Fatalf("Failed to initialize moderation ban store: %v", err)
	}
	prodStore, err := features.NewProductivityStore(filepath.Join(cfg.DataDir, "productivity.json"))
	if err != nil {
		log.Fatalf("Failed to initialize productivity store: %v", err)
	}
	socialStore, err := features.NewSocialStore(filepath.Join(cfg.DataDir, "social.json"))
	if err != nil {
		log.Fatalf("Failed to initialize social store: %v", err)
	}

	// 4. Initialize whatsmeow Client (pure-Go SQLite session store)
	waClient, err := bot.NewClient(ctx, cfg)
	if err != nil {
		log.Fatalf("Failed to initialize WhatsApp client: %v", err)
	}

	// 5. Wire up the extensible Router & Feature Modules
	router := bot.NewRouter(waClient, cfg, agyBridge, gameMgr)
	features.RegisterCustomFeatures(router, cfg.CommandPrefix)
	features.RegisterAgyFeatures(router, agyBridge, cfg.CommandPrefix)
	features.RegisterAIExtras(router, agyBridge, socialStore, cfg.CommandPrefix)
	features.RegisterModerationFeatures(router, banStore, cfg.CommandPrefix)
	features.RegisterSocialAndFunFeatures(router, socialStore, cfg.CommandPrefix)
	features.RegisterProductivityFeatures(router, prodStore, cfg.CommandPrefix)
	features.RegisterDevToolsFeatures(router, cfg.CommandPrefix)
	features.RegisterStickerFeatures(router, cfg.CommandPrefix)
	features.RegisterPowerTools(router, agyBridge, cfg.CommandPrefix)
	features.RegisterGameFeatures(router, gameMgr, cfg.CommandPrefix)
	features.RegisterDelightFeatures(router, cfg.CommandPrefix)

	// Start background scheduler for `!remind` timers
	features.StartReminderScheduler(ctx, waClient, prodStore)

	waClient.WA.AddEventHandler(router.HandleEvent)

	// 5. Connect & Authenticate (QR Code or 8-Digit Pairing Code)
	fmt.Println("======================================================")
	fmt.Println("  WhatsApp + Antigravity (agy) + Multiplayer Bot")
	fmt.Printf("  Prefix: %q | Agy Sandbox: %v |Contacts Auto-Reply: %v\n",
		cfg.CommandPrefix, cfg.AgySandbox, agyBridge.State().AutoReplyContacts())
	fmt.Println("======================================================")

	if err := waClient.ConnectAndAuthenticate(ctx); err != nil {
		log.Fatalf("Failed to connect to WhatsApp: %v", err)
	}

	// 6. Wait for Ctrl+C / SIGTERM for clean disconnect
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh

	fmt.Println("\nShutting down gracefully...")
	waClient.WA.Disconnect()
}
