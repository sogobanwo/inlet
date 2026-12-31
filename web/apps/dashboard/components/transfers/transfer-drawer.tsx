"use client";

import { CopyButton } from "@/components/ui/copy-button";
import { Drawer } from "@/components/ui/drawer";
import { KvRow } from "@/components/ui/kit";
import { StatusPill } from "@/components/ui/status-pill";
import { Mono } from "@/components/ui/table";
import { ExplorerLink, VerifyPanel } from "@/components/verify/verify-panel";
import { formatAmount, formatDate, middleTruncate } from "@/lib/format";
import type { Transfer } from "@/lib/types";

export function TransferDrawer({ transfer: t, onClose }: { transfer: Transfer; onClose: () => void }) {
  return (
    <Drawer
      open
      onClose={onClose}
      header={
        <div className="flex items-center gap-3">
          <StatusPill status={t.status} />
          <span className="font-mono text-sm text-ink">{middleTruncate(t.tx_hash)}</span>
        </div>
      }
    >
      <div className="mb-5 flex items-baseline gap-2">
        <span className="font-mono text-[1.75rem] font-medium tabular-nums text-ink">
          {formatAmount(t.amount_raw, t.asset_decimals)}
        </span>
        <span className="text-muted">{t.asset_symbol}</span>
      </div>

      {!t.asset_verified && (
        <p role="alert" className="mb-5 rounded-xl border border-err bg-err-soft px-4 py-3 text-sm text-ink">
          <b>Don&apos;t credit this deposit.</b> Anyone can issue a token called {t.asset_symbol}, and Inlet
          hasn&apos;t verified this one. No webhook was sent for it.
        </p>
      )}

      {t.status === "confirmed" && <VerifyPanel transfer={t} />}

      <h3 className="th-label mb-1.5 mt-6">Details</h3>
      <KvRow k="transaction">
        <ExplorerLink kind="tx" id={t.tx_hash} />
        <CopyButton value={t.tx_hash} />
      </KvRow>
      <KvRow k="from">
        <ExplorerLink kind="account" id={t.from_address} />
        <CopyButton value={t.from_address} />
      </KvRow>
      <KvRow k="to">
        <ExplorerLink kind="account" id={t.to_address} />
        <CopyButton value={t.to_address} />
      </KvRow>
      {t.asset_issuer && (
        <KvRow k="token issuer">
          <ExplorerLink kind="account" id={t.asset_issuer} />
          <CopyButton value={t.asset_issuer} />
        </KvRow>
      )}
      <KvRow k="memo">
        <Mono>{t.memo ? `${t.memo} (${t.memo_type})` : "—"}</Mono>
      </KvRow>
      <KvRow k="ledger">
        <Mono>{t.block_height ?? "—"}</Mono>
      </KvRow>
      <KvRow k="event index">
        <Mono>{t.event_index}</Mono>
      </KvRow>
      <KvRow k="detected">
        <Mono>{formatDate(t.created_at)}</Mono>
      </KvRow>
      <KvRow k="transfer id">
        <Mono>{middleTruncate(t.id, 8, 4)}</Mono>
        <CopyButton value={t.id} />
      </KvRow>
    </Drawer>
  );
}
