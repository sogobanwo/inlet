"use client";

import { useMemo, useState, useSyncExternalStore } from "react";
import { InletWordmark } from "@inlet/brand";
import { Btn, Card, KvRow } from "@/components/ui/kit";
import { Mono } from "@/components/ui/table";
import { ExplorerLink } from "@/components/verify/verify-panel";
import { formatAmount, formatDate } from "@/lib/format";
import { parseReceipt, type Receipt } from "@/lib/receipt";
import { stellar } from "@/lib/stellar";
import type { Anchor } from "@/lib/verify-on-stellar";

const STELLAR_DECIMALS = 7;

const onHashChange = (notify: () => void) => {
  window.addEventListener("hashchange", notify);
  return () => window.removeEventListener("hashchange", notify);
};

export function ReceiptContent() {
  // null until the browser takes over: the server never sees the "#" part.
  const hash = useSyncExternalStore(onHashChange, () => window.location.hash, () => null);
  const receipt = useMemo(() => (hash ? parseReceipt(hash) : null), [hash]);

  return (
    <main className="flex min-h-screen flex-col items-center bg-bg px-4 py-10 text-ink">
      <InletWordmark size={32} />
      <Card className="mt-8 w-full max-w-[34rem] p-6">
        <h1 className="mb-2 font-display text-[1.875rem] tracking-[-0.015em]">Check your deposit</h1>
        {hash === null ? (
          <p className="text-sm text-muted">Loading the receipt…</p>
        ) : !receipt ? (
          <p role="alert" className="text-sm leading-relaxed text-err">
            This link is incomplete or damaged. Ask the company you paid for a new one.
          </p>
        ) : receipt.proof.anchorContract !== stellar.registry ? (
          <p role="alert" className="text-sm leading-relaxed text-err">
            This receipt uses a contract we don&apos;t recognise, so it can&apos;t be trusted.
          </p>
        ) : (
          <ReceiptCheck key={hash} receipt={receipt} />
        )}
      </Card>
    </main>
  );
}

type Result =
  | { state: "idle" | "checking" | "rejected" }
  | { state: "failed"; message: string }
  | { state: "verified"; anchor: Anchor };

function ReceiptCheck({ receipt: { transfer: t, proof } }: { receipt: Receipt }) {
  const [result, setResult] = useState<Result>({ state: "idle" });

  const check = async () => {
    setResult({ state: "checking" });
    try {
      // Loaded on demand: the Stellar SDK is large.
      const { verifyOnStellar } = await import("@/lib/verify-on-stellar");
      const anchor = await verifyOnStellar(t, proof);
      setResult(anchor ? { state: "verified", anchor } : { state: "rejected" });
    } catch (e) {
      setResult({ state: "failed", message: e instanceof Error ? e.message : "Unknown error" });
    }
  };

  return (
    <>
      <p className="mb-5 text-sm leading-relaxed text-muted">
        Your browser asks a public contract on {stellar.networkName}{" "}
        whether this deposit was recorded for this customer. The answer doesn&apos;t come from Inlet or the company you paid.
      </p>
      <KvRow k="amount">
        <Mono>{formatAmount(t.amount_raw, STELLAR_DECIMALS)}</Mono>
      </KvRow>
      <KvRow k="payment">
        <ExplorerLink kind="tx" id={t.tx_hash} />
      </KvRow>
      <KvRow k="contract">
        <ExplorerLink kind="contract" id={proof.anchorContract} />
      </KvRow>
      <div className="py-[9px]">
        <div className="mb-1 font-mono text-[0.8125rem] text-muted">customer ID</div>
        <Mono className="break-all">{proof.customerId}</Mono>
      </div>
      <p className="mb-5 mt-3 text-[0.8125rem] leading-relaxed text-muted">
        Check that this is the customer ID you were given before you paid, and open the payment to
        see which asset was sent.
      </p>
      <Btn onClick={check} disabled={result.state === "checking"}>
        {result.state === "checking" ? "Asking Stellar…" : "Check on Stellar"}
      </Btn>
      <div role="status" className="mt-4 text-sm leading-relaxed">
        {result.state === "verified" && (
          <span className="text-ok">
            ✓ Verified. This deposit was recorded for customer {proof.customerId} and published{" "}
            {formatDate(result.anchor.timestamp * 1000)}.
          </span>
        )}
        {result.state === "rejected" && (
          <span className="text-err">
            ✕ Rejected. The contract has no record of this deposit for this customer.
          </span>
        )}
        {result.state === "failed" && (
          <span className="text-err">Couldn&apos;t complete the check: {result.message}</span>
        )}
      </div>
    </>
  );
}
