export type Currency = "XLM" | "USDC" | "EURC";

/**
 * The money the shop takes, all of it on Stellar's test network. Anyone can
 * issue a token called USDC, so the issuer is what makes one real. These are
 * Circle's: https://developers.circle.com/stablecoins/usdc-contract-addresses
 */
export const issuers: Record<Currency, string | null> = {
  XLM: null,
  USDC: "GBBD47IF6LWK7P7MDEVSCWR7DPUWV3NY3DTQEVFL4NAT4AQH3ZLLFLA5",
  EURC: "GB3Q6QDZYTHWT7E5PVS3W7FUT5GVAFC5KSZFFLPU25GO7VTC3NM2ZTVO",
};

export const currencies = Object.keys(issuers) as Currency[];

export const isCurrency = (value: unknown): value is Currency =>
  currencies.some((currency) => currency === value);
