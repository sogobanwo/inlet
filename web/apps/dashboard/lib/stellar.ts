const mainnet = process.env.NEXT_PUBLIC_STELLAR_NETWORK === "public";

export const stellar = {
  passphrase: mainnet
    ? "Public Global Stellar Network ; September 2015"
    : "Test SDF Network ; September 2015",
  rpcUrl: process.env.NEXT_PUBLIC_SOROBAN_RPC_URL ?? "https://soroban-testnet.stellar.org",
  networkName: mainnet ? "Stellar" : "Stellar testnet",
};

/** Link to a public explorer, so nothing here has to be taken on trust. */
export function explorerUrl(kind: "tx" | "contract" | "account", id: string): string {
  return `https://stellar.expert/explorer/${mainnet ? "public" : "testnet"}/${kind}/${id}`;
}
