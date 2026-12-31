package stellar

// KnownAsset is a token Inlet trusts without a staff review.
type KnownAsset struct{ Symbol, Issuer string }

// KnownAssets lists Circle's official tokens on a network ("testnet" or "public"), from
// https://developers.circle.com/stablecoins/usdc-contract-addresses and
// https://developers.circle.com/stablecoins/eurc-contract-addresses.
func KnownAssets(networkName string) []KnownAsset {
	switch networkName {
	case "testnet":
		return []KnownAsset{
			{"USDC", "GBBD47IF6LWK7P7MDEVSCWR7DPUWV3NY3DTQEVFL4NAT4AQH3ZLLFLA5"},
			{"EURC", "GB3Q6QDZYTHWT7E5PVS3W7FUT5GVAFC5KSZFFLPU25GO7VTC3NM2ZTVO"},
		}
	case "public", "mainnet":
		return []KnownAsset{
			{"USDC", "GA5ZSEJYB37JRC5AVCIA5MOP4RHTM335X2KGX3IHOJAPP5RE34K4KZVN"},
			{"EURC", "GDHU6WRG4IEQXM5NZ4BMPKOXHW76MZM4Y2IEMFDVXBSDP6SJY4ITNPP2"},
		}
	}
	return nil
}
