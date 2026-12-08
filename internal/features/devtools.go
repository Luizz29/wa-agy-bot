package features

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"math"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"wa-agy-bot/internal/bot"
)

var (
	shorthandNumRe = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(jt|juta|rb|ribu|k)\b`)
	powerExprRe    = regexp.MustCompile(`(\d+(?:\.\d+)?|\([^()]+\))\s*(?:\^|\*\*)\s*(\d+(?:\.\d+)?|\([^()]+\))`)
)

// RegisterDevToolsFeatures wires `!calc`, `!shorturl`, `!passgen`, and `!dev` (`uuid`/`b64`/`sha256`/`unix`).
func RegisterDevToolsFeatures(r *bot.Router, prefix string) {
	// 20a. !calc <math expression>
	r.RegisterCommand(bot.Command{
		Name:        "calc",
		Aliases:     []string{"math", "hitung"},
		Category:    "🚀 Power Tools & AI Automations",
		Usage:       fmt.Sprintf("%scalc <expression>", prefix),
		Description: "Safe math calculator supporting (), +, -, *, /, %, ^, sqrt(), and k/jt shorthand",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			expr := strings.TrimSpace(ic.RawArgs)
			if expr == "" {
				return ic.Reply(ctx, fmt.Sprintf("Usage: `%scalc (350k * 1.11) / 4` or `%scalc sqrt(144) + 2^10`", prefix, prefix))
			}
			val, err := EvalMathExpression(expr)
			if err != nil {
				return ic.Reply(ctx, fmt.Sprintf("⚠️ Invalid expression: %v", err))
			}
			return ic.Reply(ctx, fmt.Sprintf("🧮 *Calculator*\n`%s`  =  *%s*", expr, formatMoney(val)))
		},
	})

	// 20b. !shorturl <url>
	r.RegisterCommand(bot.Command{
		Name:        "shorturl",
		Aliases:     []string{"short", "tinyurl"},
		Category:    "🚀 Power Tools & AI Automations",
		Usage:       fmt.Sprintf("%sshorturl <https://...>", prefix),
		Description: "Shorten any long URL instantly",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			target := strings.TrimSpace(ic.RawArgs)
			if target == "" {
				return ic.Reply(ctx, fmt.Sprintf("Usage: `%sshorturl https://antigravity.google/docs`", prefix))
			}
			if !strings.HasPrefix(strings.ToLower(target), "http://") && !strings.HasPrefix(strings.ToLower(target), "https://") {
				target = "https://" + target
			}
			short, err := shortenURL(ctx, target)
			if err != nil {
				return fmt.Errorf("URL shortener failed: %w", err)
			}
			return ic.Reply(ctx, fmt.Sprintf("🔗 *Shortened URL:*\n%s", short))
		},
	})

	// 20c. !passgen [length]
	r.RegisterCommand(bot.Command{
		Name:        "passgen",
		Aliases:     []string{"pw", "password"},
		Category:    "🚀 Power Tools & AI Automations",
		Usage:       fmt.Sprintf("%spassgen [length 8-64]", prefix),
		Description: "Generate a cryptographically strong random password",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			length := 18
			if len(ic.Args) >= 1 {
				if n, err := strconv.Atoi(ic.Args[0]); err == nil && n >= 8 && n <= 64 {
					length = n
				}
			}
			pw := generateCryptoPassword(length)
			return ic.Reply(ctx, fmt.Sprintf("🔐 *Generated Password (%d chars):*\n`%s`", length, pw))
		},
	})

	// 20d. !dev <uuid | b64enc | b64dec | sha256 | unix>
	r.RegisterCommand(bot.Command{
		Name:        "dev",
		Aliases:     []string{"encode", "hash", "uuid"},
		Category:    "🚀 Power Tools & AI Automations",
		Usage:       fmt.Sprintf("%sdev <uuid | b64enc <txt> | b64dec <txt> | sha256 <txt> | unix [ts]>", prefix),
		Description: "Developer Swiss-Army toolkit (UUIDv4, Base64, SHA-256, Unix Timestamp)",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			if ic.Command == "uuid" || (len(ic.Args) >= 1 && strings.EqualFold(ic.Args[0], "uuid")) {
				return ic.Reply(ctx, fmt.Sprintf("🆔 *UUID v4:*\n`%s`", uuid.NewString()))
			}
			if len(ic.Args) == 0 {
				return ic.Reply(ctx, fmt.Sprintf(
					"🛠️ *Dev Toolkit Usage:*\n"+
						"• `%sdev uuid`\n"+
						"• `%sdev b64enc hello world`\n"+
						"• `%sdev b64dec aGVsbG8gd29ybGQ=`\n"+
						"• `%sdev sha256 secret`\n"+
						"• `%sdev unix [timestamp]`",
					prefix, prefix, prefix, prefix, prefix,
				))
			}

			sub := strings.ToLower(ic.Args[0])
			payload := strings.TrimSpace(strings.TrimPrefix(ic.RawArgs, ic.Args[0]))

			switch sub {
			case "b64enc", "b64":
				return ic.Reply(ctx, fmt.Sprintf("📦 *Base64 Encoded:*\n`%s`", base64.StdEncoding.EncodeToString([]byte(payload))))
			case "b64dec":
				raw, err := base64.StdEncoding.DecodeString(payload)
				if err != nil {
					return ic.Reply(ctx, "⚠️ Invalid Base64 input.")
				}
				return ic.Reply(ctx, fmt.Sprintf("📂 *Base64 Decoded:*\n`%s`", string(raw)))
			case "sha256", "hash":
				sum := sha256.Sum256([]byte(payload))
				return ic.Reply(ctx, fmt.Sprintf("#️⃣ *SHA-256:*\n`%s`", hex.EncodeToString(sum[:])))
			case "unix", "ts", "time":
				if payload == "" {
					now := time.Now()
					return ic.Reply(ctx, fmt.Sprintf("🕒 *Current Unix Timestamp:*\n• Seconds: `%d`\n• Millis: `%d`\n• ISO: `%s`", now.Unix(), now.UnixMilli(), now.Format(time.RFC3339)))
				}
				ts, err := strconv.ParseInt(payload, 10, 64)
				if err != nil {
					return ic.Reply(ctx, "⚠️ Enter a valid numeric Unix timestamp.")
				}
				var t time.Time
				if ts > 1_000_000_000_000 {
					t = time.UnixMilli(ts)
				} else {
					t = time.Unix(ts, 0)
				}
				return ic.Reply(ctx, fmt.Sprintf("🕒 *Parsed Timestamp:*\n• Local: `%s`\n• UTC: `%s`", t.Local().Format(time.RFC3339), t.UTC().Format(time.RFC3339)))
			default:
				return ic.Reply(ctx, fmt.Sprintf("Unknown dev tool `%s`. Run `%sdev` for usage.", sub, prefix))
			}
		},
	})
}

// EvalMathExpression safely evaluates math expressions using Go's stdlib AST parser.
func EvalMathExpression(raw string) (float64, error) {
	expanded := shorthandNumRe.ReplaceAllStringFunc(raw, func(m string) string {
		parts := shorthandNumRe.FindStringSubmatch(m)
		if len(parts) < 3 {
			return m
		}
		v, err := strconv.ParseFloat(parts[1], 64)
		if err != nil {
			return m
		}
		unit := strings.ToLower(parts[2])
		if unit == "jt" || unit == "juta" {
			return strconv.FormatFloat(v*1_000_000, 'f', -1, 64)
		}
		return strconv.FormatFloat(v*1_000, 'f', -1, 64)
	})
	expanded = strings.ReplaceAll(expanded, "×", "*")
	expanded = strings.ReplaceAll(expanded, "÷", "/")
	for powerExprRe.MatchString(expanded) {
		expanded = powerExprRe.ReplaceAllString(expanded, "pow($1,$2)")
	}

	node, err := parser.ParseExpr(expanded)
	if err != nil {
		return 0, errors.New("syntax error")
	}
	res, err := evalAST(node)
	if err != nil {
		return 0, err
	}
	if math.IsNaN(res) || math.IsInf(res, 0) {
		return 0, errors.New("result is undefined or infinite")
	}
	return res, nil
}

func evalAST(n ast.Expr) (float64, error) {
	switch e := n.(type) {
	case *ast.BasicLit:
		if e.Kind != token.INT && e.Kind != token.FLOAT {
			return 0, errors.New("unsupported literal")
		}
		return strconv.ParseFloat(e.Value, 64)
	case *ast.ParenExpr:
		return evalAST(e.X)
	case *ast.UnaryExpr:
		v, err := evalAST(e.X)
		if err != nil {
			return 0, err
		}
		switch e.Op {
		case token.SUB:
			return -v, nil
		case token.ADD:
			return v, nil
		default:
			return 0, errors.New("unsupported unary operator")
		}
	case *ast.BinaryExpr:
		l, err := evalAST(e.X)
		if err != nil {
			return 0, err
		}
		r, err := evalAST(e.Y)
		if err != nil {
			return 0, err
		}
		switch e.Op {
		case token.ADD:
			return l + r, nil
		case token.SUB:
			return l - r, nil
		case token.MUL:
			return l * r, nil
		case token.QUO:
			if r == 0 {
				return 0, errors.New("division by zero")
			}
			return l / r, nil
		case token.REM:
			if r == 0 {
				return 0, errors.New("modulo by zero")
			}
			return math.Mod(l, r), nil
		case token.XOR: // `a ^ b` -> power!
			return math.Pow(l, r), nil
		default:
			return 0, errors.New("unsupported operator")
		}
	case *ast.Ident:
		switch strings.ToLower(e.Name) {
		case "pi":
			return math.Pi, nil
		case "e":
			return math.E, nil
		default:
			return 0, fmt.Errorf("unknown identifier %q", e.Name)
		}
	case *ast.CallExpr:
		ident, ok := e.Fun.(*ast.Ident)
		if !ok {
			return 0, errors.New("unsupported function call")
		}
		fnName := strings.ToLower(ident.Name)
		if fnName == "pow" && len(e.Args) == 2 {
			base, err := evalAST(e.Args[0])
			if err != nil {
				return 0, err
			}
			exp, err := evalAST(e.Args[1])
			if err != nil {
				return 0, err
			}
			return math.Pow(base, exp), nil
		}
		if len(e.Args) != 1 {
			return 0, errors.New("unsupported function call")
		}
		arg, err := evalAST(e.Args[0])
		if err != nil {
			return 0, err
		}
		switch fnName {
		case "sqrt":
			return math.Sqrt(arg), nil
		case "abs":
			return math.Abs(arg), nil
		case "round":
			return math.Round(arg), nil
		case "sin":
			return math.Sin(arg), nil
		case "cos":
			return math.Cos(arg), nil
		default:
			return 0, fmt.Errorf("unknown function %q", ident.Name)
		}
	default:
		return 0, errors.New("unsupported expression")
	}
}

func shortenURL(parentCtx context.Context, target string) (string, error) {
	ctx, cancel := context.WithTimeout(parentCtx, 8*time.Second)
	defer cancel()

	apiURL := "https://is.gd/create.php?format=simple&url=" + url.QueryEscape(target)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 512))
	if err != nil {
		return "", err
	}
	short := strings.TrimSpace(string(body))
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(short, "http") {
		return "", fmt.Errorf("service returned: %s", short)
	}
	return short, nil
}

const pwChars = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789!@#$%&*-_=+"

func generateCryptoPassword(length int) string {
	var b strings.Builder
	max := big.NewInt(int64(len(pwChars)))
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			b.WriteByte(pwChars[i%len(pwChars)])
		} else {
			b.WriteByte(pwChars[n.Int64()])
		}
	}
	return b.String()
}
