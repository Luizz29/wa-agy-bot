package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"
	"wa-agy-bot/internal/agy"
	"wa-agy-bot/internal/bot"
	"wa-agy-bot/internal/coinipc"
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
		log.Fatalf("Failed to initialize AI bridge: %v", err)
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
	dashboardUser, err := user.Lookup("wa-dashboard")
	if err != nil {
		log.Fatalf("Dashboard IPC identity unavailable: %v", err)
	}
	allowedUID, err := strconv.Atoi(dashboardUser.Uid)
	if err != nil {
		log.Fatalf("Dashboard IPC identity invalid: %v", err)
	}
	admGroup, err := user.LookupGroup("adm")
	if err != nil {
		log.Fatalf("Dashboard IPC group unavailable: %v", err)
	}
	admGID, err := strconv.Atoi(admGroup.Gid)
	if err != nil {
		log.Fatalf("Dashboard IPC group invalid: %v", err)
	}
	if err := os.Chown("/run/wa-agy-bot", -1, admGID); err != nil {
		log.Fatalf("Failed to set coin IPC directory group: %v", err)
	}
	if err := os.Chmod("/run/wa-agy-bot", 0o770); err != nil {
		log.Fatalf("Failed to set coin IPC directory mode: %v", err)
	}
	coinServer, err := coinipc.Listen("/run/wa-agy-bot/coins.sock", allowedUID, func(phone string, amount int) (int, error) {
		profile, ok := socialStore.InjectCoins(phone+"@s.whatsapp.net", amount)
		if !ok {
			return 0, fmt.Errorf("profile missing or update failed")
		}
		return profile.Coins, nil
	})
	if err != nil {
		log.Fatalf("Failed to start coin IPC: %v", err)
	}
	if err := os.Chown("/run/wa-agy-bot/coins.sock", -1, admGID); err != nil {
		log.Fatalf("Failed to set coin IPC group: %v", err)
	}
	go func() {
		if err := coinServer.Serve(ctx); err != nil {
			log.Printf("Coin IPC stopped: %v", err)
		}
	}()

	slotConfigStore, err := features.NewSlotConfigStore("/var/lib/wa-dashboard/slots_config.json")
	if err != nil {
		log.Fatalf("Failed to initialize slots config: %v", err)
	}
	slotWinOnceStore, err := features.NewSlotWinOnceStore("/var/lib/wa-dashboard/slots_one_time_win.json")
	if err != nil {
		log.Fatalf("Failed to initialize one-time slots win: %v", err)
	}

	// 4. Initialize whatsmeow Client (pure-Go SQLite session store)
	waClient, err := bot.NewClient(ctx, cfg)
	if err != nil {
		log.Fatalf("Failed to initialize WhatsApp client: %v", err)
	}

	// 5. Wire up the extensible Router & Feature Modules
	router := bot.NewRouter(waClient, cfg, agyBridge, gameMgr)
	router.SetFeatureStore(bot.NewFeatureStore("/var/lib/wa-dashboard/feature_flags.json"))
	features.RegisterCustomFeatures(router, cfg.CommandPrefix)
	features.RegisterAgyFeatures(router, agyBridge, cfg.CommandPrefix)
	features.RegisterAIExtras(router, agyBridge, socialStore, cfg.CommandPrefix)
	features.RegisterModerationFeatures(router, banStore, cfg.CommandPrefix)
	// Anti-spam guard: per-sender cooldown (SPAM_COOLDOWN_SEC, default 10s).
	// Registered after the ban guard so banned users are still auto-kicked,
	// but before other middlewares/features so spam is dropped before any
	// reply is sent (commands, games, triggers, agy auto-reply). Owner exempt.
	router.Use(bot.NewRateLimiter(cfg.SpamCooldown).Middleware())
	features.RegisterSocialAndFunFeatures(router, socialStore, slotConfigStore, slotWinOnceStore, cfg.CommandPrefix)
	features.RegisterSlotApprovalCommand(router, socialStore, cfg.CommandPrefix)
	features.RegisterProductivityFeatures(router, prodStore, cfg.CommandPrefix)
	features.RegisterDevToolsFeatures(router, cfg.CommandPrefix)
	features.RegisterStickerFeatures(router, cfg.CommandPrefix)
	features.RegisterImageConvertFeatures(router, cfg.CommandPrefix)
	features.RegisterMusicFeatures(router, cfg)
	features.RegisterHamaFeature(router, slotConfigStore)
	features.RegisterPowerTools(router, agyBridge, cfg.CommandPrefix)
	features.RegisterGameFeatures(router, gameMgr, cfg.CommandPrefix)
	features.RegisterDelightFeatures(router, cfg.CommandPrefix)
	if err := bot.WriteFeatureCatalog("/var/lib/wa-dashboard/feature_catalog.json", router.AllCommands()); err != nil {
		log.Fatalf("Failed to publish dashboard feature catalog: %v", err)
	}

	// Start background scheduler for `!remind` timers
	features.StartReminderScheduler(ctx, waClient, prodStore)

	waClient.WA.AddEventHandler(router.HandleEvent)

	// 5. Connect & Authenticate (QR Code or 8-Digit Pairing Code)
	fmt.Println("======================================================")
	fmt.Println("  WhatsApp + Hermes (Codex) + Multiplayer Bot")
	fmt.Printf("  Prefix: %q | AI: %s | Contacts Auto-Reply: %v\n",
		cfg.CommandPrefix, map[bool]string{true: "Hermes/Codex", false: "agy CLI"}[cfg.LLMProvider == "hermes-codex" || cfg.LLMProvider == "hermes-api"], agyBridge.State().AutoReplyContacts())
	if cfg.SpamCooldown > 0 {
		fmt.Printf("  Anti-spam: %v cooldown per sender (owner exempt)\n", cfg.SpamCooldown)
	} else {
		fmt.Println("  Anti-spam: disabled (SPAM_COOLDOWN_SEC=0)")
	}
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
