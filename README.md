# WhatsApp + Antigravity (`agy`) + Turn-Based Multiplayer Bot (Go + `whatsmeow`)

A modular WhatsApp bot built in **Go** using [`go.mau.fi/whatsmeow`](https://pkg.go.dev/go.mau.fi/whatsmeow) with a **pure-Go SQLite** store (`modernc.org/sqlite` — works out of the box on Windows without `gcc`/CGO).

## Key Features

1. **Google Antigravity (`agy`) AI Responder (Text + Images/PDF/Audio/Video)**
   - Bridges incoming WhatsApp chats directly to your local `agy` CLI (`agy -p ... --output-format json --conversation <id>`) inside an isolated, sandboxed workspace (`./data/agy_workspace`).
   - **Multimodal Media Support**: Automatically downloads attached or quoted WhatsApp images, stickers, PDFs, audio, and video so `agy` can inspect them via `read_file` and reply with the analysis!
   - **Per-sender multi-turn memory**: Each WhatsApp user gets their own `conversation_id` persisted in `./data/agy_state.json` (can reset anytime via `!reset`).
   - **Hybrid Triggering**:
     - `!ask <question>` (or `!agy <question>`, `!ai <question>`) works anywhere (DMs & Group Chats).
     - **Toggleable Saved-Contacts & Per-Chat Auto-Reply**: Automatically forward DMs from your saved WhatsApp contacts (or specific chats) to `agy` and send the answer back with native `"typing..."` indicators!

2. **Turn-Based Multiplayer Game Engine (Group Chats & Cross-DM Room Codes)**
   - Strict turn rotation: **Player 1 → Player 2 → Player 3 → …** (automatically skips eliminated players in survival games).
   - **Playable in Group Chats OR across separate Private DMs** using 4-character Room Codes!
   - **5 Built-In Multiplayer Games**:
     - `ttt` — **Tic-Tac-Toe** (2 players, ❌ vs ⭕)
     - `c4` — **Connect Four** (2 players, 6×7 gravity grid 🔴 vs 🟡)
     - `wordchain` — **Word Chain / Sambung Kata** (2–8 players rotating turns)
     - `bomb` — **Number Bomb / Tebak Bom** (2–8 players narrowing a secret bomb range)
     - `undercover` — **Undercover Secret Word Party** (3–8 players! Bot privately DMs each player a secret word; players give clues in turn and vote out the Undercover!)
   - During your turn, send your move directly (e.g. `5` or `apple`) or via `!move <input>`.

3. **Creative Studio & Power Tools**
   - **Pure-Go WhatsApp Sticker & Meme Maker (`!sticker` / `!s`)**: Convert any photo into a 512×512 transparent WebP sticker (with optional `TOP | BOTTOM` meme text!) with zero `ffmpeg` required.
   - **Neon Text Badge Stickers (`!textsticker` / `!ts`)**: Render vibrant custom text stickers directly from text.
   - **Interactive Polls (`!poll` & `!aipoll`)**: Create native clickable WhatsApp Polls manually or let `agy` brainstorm options on any topic.
   - **AI Chat Catch-Up Summarizer (`!tldr [count]`)**: Summarize the last N group/chat messages into highlights, decisions, and action items.
   - **QR Image Generator (`!qr`) & Website Health/SSL Inspector (`!pingurl`)**: Instant PNG QR codes and HTTP latency/SSL expiry reports right in WhatsApp.

4. **Extensible Custom Feature Architecture**
   - Register new commands (`router.RegisterCommand`), global middlewares (`router.Use`), non-prefix triggers (`router.RegisterTrigger`), or new games (`gameMgr.RegisterGame`).

---

## Quick Start

```powershell
cd "C:\Users\alfaluis bintang\wa-agy-bot"

# Optional: copy .env.example to .env to customize settings
Copy-Item .env.example .env

# Run the bot
go run ./cmd/bot
```

On first launch:
- **QR Login (default)**: Scan the QR code printed in your terminal from **WhatsApp → Linked Devices → Link a Device**.
- **8-Digit Pairing Code (alternative)**: Set `PAIR_PHONE_NUMBER=628xxxxxxxxxx` in `.env` before starting, then enter the printed 8-digit code in WhatsApp.

---

## Commands Reference

### 🤖 Antigravity (`agy`) Commands
| Command | Description |
| :--- | :--- |
| `!ask <prompt>` / `!agy <prompt>` | Ask Antigravity (`agy`) from any chat |
| `!reset` / `!newchat` | Reset your conversation history with `agy` |
| `!autoreply status` | *(Owner)* View current auto-reply settings |
| `!autoreply contacts on\|off` | *(Owner)* Toggle auto-forwarding DMs from all saved WhatsApp contacts to `agy` |
| `!autoreply on\|off\|default [phone]` | *(Owner)* Enable, mute, or reset auto-reply for the current chat or a phone number |

### 🎮 Multiplayer Game Commands
| Command | Description |
| :--- | :--- |
| `!game list` | List all available multiplayer games and rules |
| `!game create <ttt\|c4\|wordchain\|bomb>` | Create a lobby (gives a 4-letter Room Code) |
| `!game join` | Join the active lobby in the current WhatsApp Group |
| `!game join <CODE>` | Join any room from a separate Private DM or another chat |
| `!game start` | Start a 2–8 player lobby once minimum players have joined *(2-player games auto-start!)* |
| `!move <value>` *(or direct text)* | Play your move when it is your turn |
| `!game board` | Show the current board and whose turn it is |
| `!game leave` / `!game stop` | Leave or end the active game room |

### 🛡️ Group Moderation Commands (Group Admins / Bot Owner)
| Command | Description |
| :--- | :--- |
| `!kick @user` / `!kick @08123...` *(or reply)* | Immediately remove member(s) from the group |
| `!ban @user [reason]` / `!ban @08123...` | Kick member(s) **and** auto-kick if they ever rejoin |
| `!unban <@user or phone_number>` | Remove a user from the group's ban list |
| `!banlist` | View all banned users in the current group |
| `!add <phone_number>` | Add a phone number into the group |
| `!promote @user` / `!demote @user` | Promote or demote Group Admins |
| `!tagall [message]` | Mention all group members in an announcement |
| `!welcome <on\|off\|set <msg>>` | Auto-welcome new group members with `@mention` |
| `!antilink <on\|off>` | Block non-admins from sharing WhatsApp invite links |

### 📅 Productivity, Finance & Live Info
| Command | Description |
| :--- | :--- |
| `!remind <15m\|2h> <msg>` | Persistent timer reminder that `@mentions` you when due |
| `!todo <list\|add\|done\|clear>` | Shared per-chat checklist |
| `!note <save\|get\|list\|del>` | Save & fetch reusable quick notes in chat |
| `!split <amount> <people> [tax%]` | Smart hangout bill & tax splitter (`350k`, `1.5jt`, `11%`) |
| `!expense <add\|summary\|clear>` | Track expenses and view running totals |
| `!fx <amt> <FROM> <TO>` / `!kurs` | Live currency converter (`!kurs 100 USD IDR`) |
| `!crypto <btc\|eth\|sol\|...>` | Live crypto ticker in USD & IDR + 24h change |
| `!weather <city>` / `!cuaca` | Live temperature, feels-like, humidity & wind |

### 🧠 AI Extras, XP Economy & Mini-Games
| Command | Description |
| :--- | :--- |
| `!translate <lang> [text]` / `!tr` | Translate text or any swipe-replied message |
| `!eli5 [topic]` / `!explain` | Explain complex topics, code, or images simply |
| `!roast` / `!hype` | Playful comedy roast or wholesome hype (supports reply) |
| `!quiz [topic]` | Live A/B/C/D trivia — first right answer wins XP & Coins |
| `!daily` / `!rank` / `!top` | Daily check-in streak, player profile & XP leaderboard |
| `!suit <batu\|gunting\|kertas>` | Rock-Paper-Scissors vs bot for XP & Coins |
| `!slots` / `!spin` | Emoji arcade machine using daily coins |
| `!decide <A \| B \| C>` / `!8ball` | Random decision wheel & Magic 8-Ball |

### 🛠️ Creative, Dev & Utility Commands
| Command | Description |
| :--- | :--- |
| `!sticker [TOP \| BOTTOM]` / `!ts <txt>` | Photo-to-Sticker, Meme Sticker & Neon Text Badge Sticker |
| `!poll <Q \| Opt1 \| Opt2...>` / `!aipoll` | Native clickable WhatsApp Polls (manual or AI-generated) |
| `!tldr [count]` | AI summary of the last *N* chat messages |
| `!qr <url/text>` / `!pingurl <url>` | PNG QR generator & Website HTTP/SSL health checker |
| `!calc <expr>` | Safe math calculator (`sqrt()`, `^`, `k`/`jt` shorthand) |
| `!shorturl <url>` / `!passgen [len]` | Instant URL shortener & crypto-strong password generator |
| `!dev <uuid\|b64enc\|b64dec\|sha256\|unix>` | Developer encoding, hashing & timestamp toolkit |
| `!afk [reason]` | Auto-responder when tagged/replied while away |
| `!help [keyword]` | Categorized command menu with keyword search |
| `!ping` / `!whoami` | Bot latency & WhatsApp JID inspector |

### ✨ Social & Surprise
| Command | Description |
| :--- | :--- |
| `!snipe` | Recall the latest chat message from the bot's recent in-memory history |
| `!chatstats` | See activity counts across the last 100 recorded chat messages |
| `!coinflip` / `!dice [1-6]` | Cryptographically random coin flip or dice roll |
| `!choose A \| B \| C` | Let the bot randomly choose one option |
| `!rate <thing>` / `!ship A + B` | Playful random rating and compatibility score |
| `!compliment [name]` / `!fortune` | A random wholesome message or fortune |
| `!wordcount [text]` | Count words, characters, and lines (also works on a replied message) |

---

## Adding Your Own Custom Features & Games

- **Add a Custom WhatsApp Command or Trigger**: Open [`internal/features/custom.go`](./internal/features/custom.go) and add `r.RegisterCommand(...)` or `r.RegisterTrigger(...)`. Helpers like `ic.Reply(ctx, text)`, `ic.React(ctx, "🔥")`, `ic.Client.SendText(...)`, and `ic.Client.WithTyping(...)` are ready to use.
- **Add a Custom Multiplayer Game**: Implement the `games.Game` interface in [`internal/games/engine.go`](./internal/games/engine.go) and register it with `gameMgr.RegisterGame(NewMyGame)` in [`cmd/bot/main.go`](./cmd/bot/main.go).
