"use client";

import { useState } from "react";
import { Btn, Field, PageHeader, inputClass } from "@/components/ui/kit";
import { CopyButton } from "@/components/ui/copy-button";
import { StatusPill } from "@/components/ui/status-pill";
import { Dialog } from "@/components/ui/dialog";
import { useToast } from "@/components/providers/toast-provider";
import { useTenantScope } from "@/components/providers/tenant-provider";
import { tenants } from "@/lib/data";
import type { Tenant } from "@/lib/types";

const gridCols = "grid-cols-[1.4fr_1.1fr_0.7fr_0.8fr_1fr_0.8fr_0.9fr]";

export function TenantsContent() {
  const toast = useToast();
  const { enterTenant } = useTenantScope();
  const [selected, setSelected] = useState<Tenant>(tenants[0]);
  const [entering, setEntering] = useState(false);
  const [reason, setReason] = useState("");

  const profileStats = [
    { label: "Wallets", value: selected.wallets },
    { label: "Routes", value: selected.routes },
    { label: "Webhook endpoints", value: selected.endpoints },
    { label: "Open recon", value: selected.openRecon },
  ];

  const confirmEnter = () => {
    enterTenant({ name: selected.name, id: selected.id });
    setEntering(false);
    setReason("");
    toast("Entered tenant view · logged");
  };

  return (
    <>
      <PageHeader
        title="Tenants"
        sub="All customer organizations. Drilling in scopes your view and sets the tenant banner."
        action={
          <div className="flex h-9 max-w-[260px] flex-1 items-center gap-2 rounded-[9px] border border-line bg-bg px-3">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="var(--muted)" strokeWidth="2" strokeLinecap="round">
              <circle cx="11" cy="11" r="8" />
              <path d="m21 21-4.3-4.3" />
            </svg>
            <input placeholder="Find tenant…" className="flex-1 border-none bg-transparent text-sm text-ink outline-none" />
          </div>
        }
      />

      <div className="overflow-hidden rounded-xl border border-hair bg-surface">
        <div className={`grid ${gridCols} gap-3 border-b border-hair px-4 py-[11px]`}>
          <div className="th-label">Tenant</div>
          <div className="th-label">ID</div>
          <div className="th-label">Plan</div>
          <div className="th-label">Status</div>
          <div className="th-label text-right">Volume 30d</div>
          <div className="th-label text-right">Open recon</div>
          <div className="th-label">Created</div>
        </div>
        {tenants.map((t) => (
          <button
            key={t.id}
            type="button"
            onClick={() => setSelected(t)}
            className={`grid ${gridCols} w-full items-center gap-3 border-b border-hair px-4 py-[13px] text-left transition-colors last:border-b-0 hover:bg-[var(--hover)]`}
          >
            <span className="font-medium text-ink">{t.name}</span>
            <span className="flex items-center gap-2">
              <span className="font-mono text-[0.8125rem] tabular-nums text-muted">{t.id}</span>
              <CopyButton value={t.id} />
            </span>
            <span>
              <span className="rounded-md border border-hair px-[7px] py-0.5 text-xs text-muted">{t.plan}</span>
            </span>
            <StatusPill status={t.status} />
            <span className="text-right font-mono text-[0.8125rem] tabular-nums text-ink">{t.volume30d}</span>
            <span className="text-right font-mono text-[0.8125rem] tabular-nums text-warn">{t.openRecon}</span>
            <span className="font-mono text-[0.8125rem] text-muted">{t.createdAt}</span>
          </button>
        ))}
      </div>

      <div className="mt-2 flex items-center gap-3">
        <span className="th-label">Tenant profile</span>
        <div className="h-px flex-1 bg-hair" />
      </div>
      <div className="overflow-hidden rounded-[14px] border border-hair bg-surface">
        <div className="flex flex-wrap items-center justify-between gap-4 border-b border-hair p-5">
          <div className="flex items-center gap-3.5">
            <div className="flex h-10 w-10 items-center justify-center rounded-[10px] bg-primary-soft text-primary">◈</div>
            <div>
              <div className="text-[1.0625rem] font-semibold text-ink">{selected.name}</div>
              <div className="mt-0.5 flex items-center gap-1.5">
                <span className="font-mono text-[0.8125rem] tabular-nums text-muted">{selected.id}</span>
                <CopyButton value={selected.id} />
                <StatusPill status={selected.status} className="ml-1" />
              </div>
            </div>
          </div>
          <div className="flex gap-2.5">
            <Btn variant="secondary" onClick={() => setEntering(true)}>
              View as tenant
            </Btn>
            <Btn variant="secondary" onClick={() => toast("Adjust limits (audited)")}>
              Adjust limits
            </Btn>
            <Btn variant="danger" onClick={() => toast("Suspend requires confirm + note")}>
              Suspend
            </Btn>
          </div>
        </div>
        <div className="grid grid-cols-2 gap-3 p-5 nav:grid-cols-4">
          {profileStats.map((s) => (
            <div key={s.label} className="rounded-[10px] border border-hair bg-bg px-4 py-3.5">
              <div className="th-label mb-2">{s.label}</div>
              <div className="font-mono text-xl font-medium tabular-nums text-ink">{s.value}</div>
            </div>
          ))}
        </div>
        <div className="px-5 pb-5">
          <div className="th-label mb-2">Staff actions are audited</div>
          <div className="text-[0.8125rem] leading-normal text-muted">
            Suspend and adjust-limits require confirmation and a note, and appear in the audit log.
            Wallets, routes, and endpoints are read-only summaries. Staff never create customer
            resources.
          </div>
        </div>
      </div>

      <Dialog
        open={entering}
        onClose={() => setEntering(false)}
        title="Enter tenant view?"
        sub={`You'll see ${selected.name}'s data with a persistent banner. This is recorded in the audit log.`}
      >
        <div className="mb-[18px]">
          <Field label="Reason (required)">
            <input
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              placeholder="Support ticket #4821"
              className={inputClass}
            />
          </Field>
        </div>
        <div className="flex justify-end gap-2.5">
          <Btn variant="secondary" onClick={() => setEntering(false)}>
            Cancel
          </Btn>
          <Btn onClick={confirmEnter} disabled={!reason.trim()}>
            Enter & log
          </Btn>
        </div>
      </Dialog>
    </>
  );
}
