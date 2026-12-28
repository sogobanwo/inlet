"use client";

import { useMutation } from "@tanstack/react-query";
import { CopyButton } from "@/components/ui/copy-button";
import { Btn, KvRow } from "@/components/ui/kit";
import { Mono } from "@/components/ui/table";
import { useProof } from "@/lib/api";
import { formatAmount, formatDate, middleTruncate } from "@/lib/format";
import { receiptPath } from "@/lib/receipt";
import { explorerUrl, stellar } from "@/lib/stellar";
import type { Transfer, TransferProof } from "@/lib/types";

type Claim = "true" | "amount" | "customer";

/** The same proof, claimed by a customer who was not credited. */
function asAnotherCustomer(proof: TransferProof): TransferProof {
  return { ...proof, customerId: crypto.randomUUID() };
}

/** Checks one deposit against the public contract, from the visitor's browser. */
export function VerifyPanel({ transfer }: { transfer: Transfer }) {
  const { data: proof, isPending, error } = useProof(transfer.id);
  const falseAmount = (BigInt(transfer.amount_raw) * BigInt(10)).toString();
  const receipt = proof ? receiptPath(transfer, proof) : null;

  const check = useMutation({
    mutationFn: async (claim: Claim) => {
      if (!proof) throw new Error("The proof is not ready yet.");
      // Loaded on demand: the Stellar SDK is large and most visits never need it.
      const { verifyOnStellar } = await import("@/lib/verify-on-stellar");
      return verifyOnStellar(
        claim === "amount" ? { ...transfer, amount_raw: falseAmount } : transfer,
        claim === "customer" ? asAnotherCustomer(proof) : proof,
      );
    },
  });

  let body: React.ReactNode;
  if (isPending) body = <p className="text-[0.8125rem] text-muted">Loading the proof…</p>;
  else if (error) body = <p className="text-[0.8125rem] text-err">{error.message}</p>;
  else if (!proof?.anchorContract || !proof.anchorTxHash)
    body = (
      <p className="text-[0.8125rem] leading-relaxed text-muted">
        This deposit is waiting for the next batch to be published on {stellar.networkName}. You can
        verify it then.
      </p>
    );
  else
    body = (
      <>
        <p className="mb-3 text-[0.8125rem] leading-relaxed text-muted">
          Your browser asks the public contract directly, without going through Inlet.
        </p>
        <KvRow k="contract">
          <ExplorerLink kind="contract" id={proof.anchorContract} />
        </KvRow>
        <KvRow k="published in">
          <ExplorerLink kind="tx" id={proof.anchorTxHash} />
        </KvRow>
        <KvRow k="batch fingerprint">
          <Mono>{middleTruncate(proof.merkleRoot, 8, 6)}</Mono>
        </KvRow>
        {proof.customerId && (
          <KvRow k="credited to">
            <Mono>{middleTruncate(proof.customerId, 8, 4)}</Mono>
            <CopyButton value={proof.customerId} />
          </KvRow>
        )}
        <div className="mt-4 flex flex-wrap gap-2.5">
          <Btn onClick={() => check.mutate("true")} disabled={check.isPending}>
            {check.isPending ? "Asking Stellar…" : "Verify on Stellar"}
          </Btn>
          {check.isSuccess && (
            <Btn variant="secondary" onClick={() => check.mutate("amount")}>
              Try it with a false amount
            </Btn>
          )}
          {check.isSuccess && proof.customerId && (
            <Btn variant="secondary" onClick={() => check.mutate("customer")}>
              Try it with another customer
            </Btn>
          )}
        </div>
        <div role="status" className="mt-3 text-[0.8125rem] leading-relaxed">
          {check.isError && (
            <span className="text-err">Couldn&apos;t complete the check: {check.error.message}</span>
          )}
          {check.isSuccess && check.data && (
            <span className="text-ok">
              ✓ Verified. The contract confirms this deposit of{" "}
              {formatAmount(transfer.amount_raw, transfer.asset_decimals)} {transfer.asset_symbol} {proof.customerId && "credited to this customer "}is
              one of {check.data.txCount} in a batch published{" "}
              {formatDate(check.data.timestamp * 1000)}, in ledger {check.data.ledger}.
            </span>
          )}
          {check.isSuccess && !check.data && (
            <span className="text-err">
              ✕ Rejected.{" "}
              {check.variables === "customer"
                ? "The same deposit, claimed for another customer, is not in the batch."
                : check.variables === "amount"
                ? `The same deposit claiming ${formatAmount(falseAmount, transfer.asset_decimals)} ${transfer.asset_symbol} is not in the batch.`
                : "The contract has no record of this deposit in the batch."}
            </span>
          )}
        </div>
        {receipt && (
          <p className="mt-3 border-t border-hair pt-3 text-[0.8125rem] leading-relaxed text-muted">
            <a href={receipt} target="_blank" rel="noreferrer" className="font-medium text-primary hover:underline">
              Open the customer&apos;s receipt ↗
            </a>{" "}
            Send this link to your customer. They can check the deposit without an account.
          </p>
        )}
      </>
    );

  return (
    <section className="rounded-xl border border-primary-line bg-primary-soft p-4">
      <h3 className="mb-2 text-sm font-semibold text-ink">Proof</h3>
      {body}
    </section>
  );
}

export function ExplorerLink({ kind, id }: { kind: "tx" | "contract" | "account"; id: string }) {
  return (
    <a
      href={explorerUrl(kind, id)}
      target="_blank"
      rel="noreferrer"
      onClick={(e) => e.stopPropagation()}
      className="font-mono text-[0.8125rem] text-primary hover:underline"
    >
      {middleTruncate(id, 8, 6)} ↗
    </a>
  );
}
