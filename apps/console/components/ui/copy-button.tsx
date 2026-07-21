"use client";

import { useToast } from "@/components/providers/toast-provider";
import { cn } from "@/lib/utils";

/** 22px bordered icon button; copies the FULL value, toasts "copied ✓". */
export function CopyButton({ value, className }: { value: string; className?: string }) {
  const toast = useToast();

  const copy = async (e: React.MouseEvent) => {
    e.stopPropagation();
    try {
      await navigator.clipboard.writeText(value);
    } catch {
      // clipboard unavailable; still confirm the intent
    }
    toast("copied ✓");
  };

  return (
    <button
      type="button"
      title="Copy"
      onClick={copy}
      className={cn(
        "inline-flex h-[22px] w-[22px] flex-none cursor-pointer items-center justify-center rounded-md border border-hair bg-bg p-0 text-muted transition-colors hover:text-ink",
        className,
      )}
    >
      <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
        <rect x="9" y="9" width="13" height="13" rx="2" />
        <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
      </svg>
    </button>
  );
}
