package features

const slotPrankTargetUser = "6289601619016"

func slotForcedLoss(senderUser string, multiplier int, prankEnabled bool) bool {
	return prankEnabled && senderUser == slotPrankTargetUser && multiplier > 1
}

func slotBalanceTaunt(balance int) string {
	if balance == 10 {
		return "\n*GOBLOK RUNGKAT*"
	}
	return ""
}
