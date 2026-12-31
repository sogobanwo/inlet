"use client";

import { useState } from "react";
import { cn } from "@/lib/utils";
import type { CodeSample } from "@/content/code-samples";

/** Tabbed dark code panel with a copy button. */
export function CodeViewer({ samples }: { samples: CodeSample[] }) {
  const [tab, setTab] = useState(0);
  const [copied, setCopied] = useState(false);

  const active = samples[tab];

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(active.lines.map((l) => l.t).join("\n"));
    } catch {
      // clipboard unavailable; still show feedback
    }
    setCopied(true);
    setTimeout(() => setCopied(false), 1400);
  };

  return (
    <div className="overflow-hidden rounded-[14px] border border-hair bg-code-bg [color-scheme:dark] shadow-[0_24px_60px_-34px_rgba(20,22,28,0.5)]">
      <div className="flex items-center gap-2 border-b border-code-hair px-3 py-2.5">
        <div className="flex min-w-0 flex-1 gap-1 overflow-x-auto [scrollbar-width:none]">
          {samples.map((sample, i) => (
            <button
              key={sample.label}
              type="button"
              onClick={() => {
                setTab(i);
                setCopied(false);
              }}
              className={cn(
                "flex-none cursor-pointer rounded-lg px-3 py-[7px] text-[0.8125rem] font-medium transition-colors",
                i === tab
                  ? "bg-code-hair text-code-text"
                  : "text-code-muted hover:text-code-text",
              )}
            >
              {sample.label}
            </button>
          ))}
        </div>
        <button
          type="button"
          onClick={copy}
          className="flex-none cursor-pointer rounded-[7px] border border-code-hair px-2.5 py-[5px] font-mono text-xs text-code-muted transition-colors hover:text-code-text"
        >
          {copied ? "copied ✓" : "copy"}
        </button>
      </div>
      <pre className="m-0 overflow-x-auto p-5 font-mono text-[0.8125rem] leading-[1.7]">
        {active.lines.map((line, i) => (
          <div
            key={i}
            className={cn(
              "min-h-[1.4em] whitespace-pre",
              line.muted ? "text-code-muted" : "text-code-text",
            )}
          >
            {line.t}
          </div>
        ))}
      </pre>
    </div>
  );
}
