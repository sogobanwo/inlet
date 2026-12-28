const mainnet = process.env.NEXT_PUBLIC_STELLAR_NETWORK === "public";

export const stellar = {
  passphrase: mainnet
    ? "Public Global Stellar Network ; September 2015"
    : "Test SDF Network ; September 2015",
  rpcUrl: process.env.NEXT_PUBLIC_SOROBAN_RPC_URL ?? "https://soroban-testnet.stellar.org",
  /**
   * The only proof registry receipts are checked against. A receipt names its
   * own contract, and a forged one could name a contract that approves anything.
   */
  registry:
    process.env.NEXT_PUBLIC_PROOF_REGISTRY || (mainnet ? "" : "CCOPCYEWRC5HSS5E5LMBKV2WP26KCL7FFXLAQUCUISOARQCDDJ5KPEDA"),
  networkName: mainnet ? "Stellar" : "Stellar testnet",
};

/** Link to a public explorer, so nothing here has to be taken on trust. */
export function explorerUrl(kind: "tx" | "contract" | "account", id: string): string {
  return `https://stellar.expert/explorer/${mainnet ? "public" : "testnet"}/${kind}/${id}`;
}
