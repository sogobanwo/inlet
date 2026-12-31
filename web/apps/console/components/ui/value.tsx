import { CopyButton } from "@/components/ui/copy-button";
import { Mono } from "@/components/ui/table";
import { formatAmount, middleTruncate } from "@/lib/format";

/** A shortened hash or address that opens on a Stellar explorer. */
export function OnChain({ kind, id }: { kind: "tx" | "account"; id: string }) {
  return (
    <span className="inline-flex items-center gap-2">
      <a
        href={`https://stellar.expert/explorer/testnet/${kind}/${id}`}
        target="_blank"
        rel="noreferrer"
        onClick={(e) => e.stopPropagation()}
        className="font-mono text-[0.8125rem] text-primary hover:underline"
      >
        {middleTruncate(id)}
      </a>
      <CopyButton value={id} />
    </span>
  );
}

/** An amount, marked when the token could have been issued by anybody. */
export function Money({ raw, decimals, symbol, verified }: { raw: string; decimals: number; symbol: string; verified: boolean }) {
  return (
    <>
      <Mono>{formatAmount(raw, decimals)} {symbol}</Mono>
      {!verified && <span className="block text-xs text-err">Unverified token</span>}
    </>
  );
}

export function duration(seconds: number): string {
  if (seconds < 60) return `${Math.max(0, Math.round(seconds))}s`;
  if (seconds < 3600) return `${Math.floor(seconds / 60)}m`;
  if (seconds < 86400) return `${Math.floor(seconds / 3600)}h`;
  return `${Math.floor(seconds / 86400)}d`;
}
