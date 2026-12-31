"use client";

import { useState } from "react";
import { Btn } from "@/components/ui/kit";
import { CopyButton } from "@/components/ui/copy-button";

interface SecretOnceProps {
  label: string;
  headline: string;
  body: React.ReactNode;
  secret: string;
  maskPrefixLength: number;
  confirmLabel: string;
  onDismiss: () => void;
}

/** The "shown once" pattern: camel panel, masked value, reveal, copy, confirm. */
export function SecretOnce({
  label,
  headline,
  body,
  secret,
  maskPrefixLength,
  confirmLabel,
  onDismiss,
}: SecretOnceProps) {
  const [revealed, setRevealed] = useState(false);
  const masked = `${secret.slice(0, maskPrefixLength)}${"•".repeat(Math.max(0, Math.min(26, secret.length - maskPrefixLength)))}`;

  return (
    <div className="rounded-[14px] border border-accent-line bg-accent-soft p-[22px]">
      <div className="mb-3 flex items-center gap-2 text-xs font-medium uppercase tracking-[0.05em] text-accent-text">
        <span className="text-accent">⚠</span>
        {label}
      </div>
      <div className="mb-1.5 text-[0.9375rem] font-semibold text-ink">{headline}</div>
      <div className="mb-4 max-w-[52em] text-[0.8125rem] leading-normal text-muted">{body}</div>
      <div className="flex flex-wrap items-center gap-2.5">
        <div className="flex min-w-0 basis-64 grow items-center gap-2.5 rounded-[10px] border border-line bg-bg px-3.5 py-3">
          <span className="flex-1 break-all font-mono text-sm text-ink">
            {revealed ? secret : masked}
          </span>
          <CopyButton value={secret} />
        </div>
        <Btn variant="secondary" onClick={() => setRevealed((r) => !r)}>
          {revealed ? "Hide" : "Reveal"}
        </Btn>
        <Btn onClick={onDismiss}>{confirmLabel}</Btn>
      </div>
    </div>
  );
}
