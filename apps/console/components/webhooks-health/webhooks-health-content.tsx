"use client";

import { useState } from "react";
import { Drawer } from "@/components/ui/drawer";
import { PageHeader } from "@/components/ui/kit";
import { StatusPill } from "@/components/ui/status-pill";
import { ThresholdChart } from "@/components/shared/threshold-chart";
import {
  deliveryStream,
  deliverySuccessSeries,
  deliverySuccessThreshold,
  failingEndpoints,
  webhookStats,
} from "@/lib/data";
import type { FailingEndpoint } from "@/lib/types";
import { cn } from "@/lib/utils";

const endpointCols = "grid-cols-[1.8fr_1fr_0.8fr_0.9fr_0.7fr]";
const streamCols = "grid-cols-[1.1fr_1fr_0.6fr_0.7fr_0.6fr]";

export function WebhooksHealthContent() {
  const [selected, setSelected] = useState<FailingEndpoint | null>(null);

  return (
    <>
      <PageHeader
        title="Webhooks health"
        sub="Platform-wide delivery across all tenants. Distinguish tenant-side 5xx from platform issues."
      />

      <div className="grid grid-cols-2 gap-3.5 nav:grid-cols-4">
        {webhookStats.map((s) => (
          <div key={s.label} className="rounded-xl border border-hair bg-surface px-[18px] py-4">
            <div className="field-label mb-2.5 normal-case tracking-[0.04em]">{s.label}</div>
            <div className={cn("font-mono text-2xl font-medium leading-none tabular-nums", s.tone)}>
              {s.value}
            </div>
            <div className="mt-2 text-xs text-muted">{s.sub}</div>
          </div>
        ))}
      </div>

      <div>
        <div className="mb-2.5 text-sm font-semibold text-ink">Delivery success · last 60 min</div>
        <div className="rounded-[14px] border border-hair bg-surface p-5">
          <ThresholdChart
            series={deliverySuccessSeries}
            threshold={deliverySuccessThreshold}
            breachColor="var(--accent)"
          />
        </div>
      </div>

      <div>
        <div className="text-[1.0625rem] font-semibold text-ink">Endpoints currently failing</div>
        <div className="mt-[3px] text-[0.8125rem] text-muted">
          Tenant-side failures (their endpoint returning 5xx) are theirs to fix; platform issues are
          ours.
        </div>
      </div>
      <div className="overflow-hidden rounded-xl border border-hair bg-surface">
        <div className={cn("grid gap-3 border-b border-hair px-4 py-[11px]", endpointCols)}>
          <div className="th-label">Endpoint</div>
          <div className="th-label">Tenant</div>
          <div className="th-label">Status</div>
          <div className="th-label text-right">Success 24h</div>
          <div className="th-label text-right">Backlog</div>
        </div>
        {failingEndpoints.map((e) => (
          <button
            key={e.url}
            type="button"
            onClick={() => setSelected(e)}
            className={cn(
              "grid w-full items-center gap-3 border-b border-hair px-4 py-[13px] text-left transition-colors last:border-b-0 hover:bg-[var(--hover)]",
              endpointCols,
            )}
          >
            <span className="truncate font-mono text-[0.8125rem] tabular-nums text-ink">{e.url}</span>
            <span className="text-[0.8125rem] text-muted">{e.tenant}</span>
            <StatusPill status={e.status} />
            <span
              className={cn(
                "text-right font-mono text-[0.8125rem]",
                e.status === "healthy" ? "text-ok" : "text-err",
              )}
            >
              {e.success24h}
            </span>
            <span className="text-right font-mono text-[0.8125rem] tabular-nums text-warn">
              {e.backlog}
            </span>
          </button>
        ))}
      </div>

      <div className="text-[1.0625rem] font-semibold text-ink">Deliveries stream</div>
      <div className="overflow-hidden rounded-xl border border-hair bg-surface">
        <div className={cn("grid gap-3 border-b border-hair px-4 py-[11px]", streamCols)}>
          <div className="th-label">Event</div>
          <div className="th-label">Tenant</div>
          <div className="th-label">Code</div>
          <div className="th-label text-right">Attempt</div>
          <div className="th-label text-right">Time</div>
        </div>
        {deliveryStream.map((d, i) => (
          <div
            key={i}
            className={cn("grid items-center gap-3 border-b border-hair px-4 py-[13px] last:border-b-0", streamCols)}
          >
            <span className="font-mono text-[0.8125rem] tabular-nums text-primary">{d.event}</span>
            <span className="text-[0.8125rem] text-muted">{d.tenant}</span>
            <span
              className={cn(
                "font-mono text-[0.8125rem]",
                d.code >= 200 && d.code < 300 ? "text-ok" : "text-err",
              )}
            >
              {d.code}
            </span>
            <span className="text-right font-mono text-[0.8125rem] tabular-nums text-muted">{d.attempt}</span>
            <span className="text-right text-xs text-muted">{d.age}</span>
          </div>
        ))}
      </div>

      <EndpointDrawer endpoint={selected} onClose={() => setSelected(null)} />
    </>
  );
}

function EndpointDrawer({
  endpoint,
  onClose,
}: {
  endpoint: FailingEndpoint | null;
  onClose: () => void;
}) {
  if (!endpoint) return null;
  const attempts = [
    { n: 1, result: "500 · +0s", tone: "err" as const },
    { n: 2, result: "500 · +30s", tone: "err" as const },
    { n: 3, result: "retry in 2m 14s", tone: "warn" as const },
  ];
  const toneClass = { ok: "text-ok", warn: "text-warn", err: "text-err" };

  return (
    <Drawer
      open={!!endpoint}
      onClose={onClose}
      width={500}
      header={
        <div className="flex items-center gap-3">
          <StatusPill status={endpoint.status} />
          <span className="font-mono text-[0.8125rem] text-ink">
            {endpoint.url.replace("https://", "")}
          </span>
        </div>
      }
    >
      <div className="mb-[18px] rounded-[10px] border border-err bg-err-soft px-3.5 py-3 text-[0.8125rem] text-err">
        {endpoint.tenantSide ? (
          <>
            Tenant-side failure: the endpoint is returning <b>500</b>. This is the tenant&apos;s
            server, not a platform issue.
          </>
        ) : (
          <>This endpoint is failing on our side. Platform is investigating.</>
        )}
      </div>
      <div className="th-label mb-2">Attempt history</div>
      <div className="flex flex-col gap-2 font-mono text-[0.8125rem]">
        {attempts.map((a) => (
          <div
            key={a.n}
            className="flex justify-between border-b border-hair py-2 last:border-b-0"
          >
            <span className="text-muted">attempt {a.n}</span>
            <span className={toneClass[a.tone]}>{a.result}</span>
          </div>
        ))}
      </div>
    </Drawer>
  );
}
