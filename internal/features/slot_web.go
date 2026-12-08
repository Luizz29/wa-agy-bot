package features

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const slotWebURL = "https://slots.luizz.my.id/"

var slotWebTransferEndpoint = "http://127.0.0.1:8765/internal/transfer"

type slotWebAccount struct {
	Username string
	Phone    string
}

func slotWebAccountForPhone(phone string) (slotWebAccount, bool) {
	accounts := map[string]string{
		"6281236406190": "bendo",
		"6289601619016": "eko",
		"6285109530999": "dodo",
		"6282337690959": "edi",
		"6282132160331": "sugeng",
		"6282132420140": "agos",
	}
	username, ok := accounts[phone]
	if !ok {
		return slotWebAccount{}, false
	}
	return slotWebAccount{Username: username, Phone: phone}, true
}

type slotTransferPayload struct {
	TransferID string `json:"transfer_id"`
	Username   string `json:"username"`
	Phone      string `json:"phone"`
	Amount     int    `json:"amount"`
}

type slotTransferResult struct {
	OK bool `json:"ok"`
}

func parseSlotWebMoveAmount(rawArgs string) (int, error) {
	parts := strings.Fields(strings.TrimSpace(rawArgs))
	if len(parts) != 3 || !strings.EqualFold(parts[0], "inbrowser") || !strings.EqualFold(parts[1], "move") {
		return 0, errors.New("format: !slots inbrowser move <jumlah>")
	}
	amount, err := strconv.Atoi(parts[2])
	if err != nil || amount < 1 {
		return 0, errors.New("jumlah pemindahan harus angka positif")
	}
	return amount, nil
}

func migrateSlotWalletToWeb(ctx context.Context, social *SocialStore, jid, phone, name string, account slotWebAccount, amount int) error {
	token := strings.TrimSpace(os.Getenv("SLOTS_INTERNAL_TOKEN"))
	if len(token) < 32 {
		return errors.New("website transfer integration is not configured")
	}
	migration, ok := social.PrepareSlotWebTransferAmount(jid, name, account.Username, amount)
	if !ok {
		return errors.New("wallet transfer could not be reserved")
	}
	payload, err := json.Marshal(slotTransferPayload{
		TransferID: migration.ID,
		Username:   account.Username,
		Phone:      phone,
		Amount:     migration.Amount,
	})
	if err != nil {
		return err
	}
	reqCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, slotWebTransferEndpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Slots-Internal-Token", token)
	resp, err := (&http.Client{Timeout: 6 * time.Second}).Do(req)
	if err != nil {
		return fmt.Errorf("website did not confirm the transfer: %w", err)
	}
	defer resp.Body.Close()
	var result slotTransferResult
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 2048)).Decode(&result) != nil || !result.OK {
		return errors.New("website rejected or did not confirm the transfer")
	}
	if !social.CompleteSlotWebTransfer(jid, migration.ID) {
		return errors.New("website credited the wallet but bot could not mark transfer complete; retry is safe")
	}
	return nil
}
