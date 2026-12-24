"use client";

import { middleTruncate } from "@/lib/format";

interface PipelineCardProps {
  memo: string;
  txHash: string;
  root: string;
  label?: string;
}

/** The live deposit pipeline with the camel dot travelling the stages. */
export function PipelineCard({ memo, txHash, root, label = "Sandbox deposit" }: PipelineCardProps) {
  const stages = [
    { n: "1", delay: "0s", label: "Detected on-chain", value: `tx ${middleTruncate(txHash, 8, 4)}` },
    { n: "2", delay: "2s", label: "Route resolved", value: `memo '${memo}' → acct_09fa` },
    { n: "3", delay: "4s", label: "Attributed", value: "25.0000000 XLM" },
    { n: "4", delay: "6s", label: "Proof issued", value: `root ${middleTruncate(root, 4, 4)} ✓` },
  ];

  return (
    <div className="mx-auto max-w-[500px] rounded-2xl border border-hair bg-surface p-[22px] shadow-[0_24px_60px_-34px_rgba(20,22,28,0.4)]">
      <div className="mb-4 flex items-center justify-between">
        <span className="field-label">{label}</span>
        <span className="inline-flex items-center gap-1.5 text-xs text-ok">
          <span
            className="h-[7px] w-[7px] rounded-full bg-ok"
            style={{ animation: "inlet-glow 2s ease-in-out infinite" }}
          />
          arriving
        </span>
      </div>
      <div className="relative flex flex-col gap-2">
        <div className="absolute bottom-1.5 left-6 top-1.5 w-[2px] bg-hair" />
        {stages.map((stage) => (
          <div
            key={stage.n}
            className="relative z-[1] flex items-center gap-3 rounded-[10px] border border-hair bg-bg px-[13px] py-[11px] text-left"
            style={{ animation: "inlet-stage 8s ease-in-out infinite", animationDelay: stage.delay }}
          >
            <div className="flex h-6 w-6 flex-none items-center justify-center rounded-[7px] bg-primary-soft text-xs font-semibold text-primary">
              {stage.n}
            </div>
            <div className="min-w-0">
              <div className="text-[0.6875rem] uppercase tracking-[0.04em] text-muted">
                {stage.label}
              </div>
              <div className="overflow-hidden text-ellipsis whitespace-nowrap font-mono text-[0.8125rem] text-ink">
                {stage.value}
              </div>
            </div>
          </div>
        ))}
        <div
          className="absolute left-[21px] z-[2] h-[9px] w-[9px] rounded-full bg-accent"
          style={{
            boxShadow: "0 0 12px 2px var(--glow-camel)",
            animation: "inlet-dot 8s cubic-bezier(0.5,0,0.5,1) infinite",
          }}
        />
      </div>
    </div>
  );
}
