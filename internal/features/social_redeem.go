package features

const redeemAdminPhone = "6285109530999"

func isRedeemAdmin(jidUser string) bool {
	return jidUser == redeemAdminPhone
}
