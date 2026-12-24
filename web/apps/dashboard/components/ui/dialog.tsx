"use client";

import { useEffect } from "react";

interface DialogProps {
  open: boolean;
  onClose: () => void;
  title: string;
  sub?: string;
  width?: number;
  children: React.ReactNode;
}

/** Centered modal over a dimmed backdrop. Esc and backdrop click close it. */
export function Dialog({ open, onClose, title, sub, width = 420, children }: DialogProps) {
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  if (!open) return null;

  return (
    <div
      onClick={onClose}
      className="fixed inset-0 z-[70] flex items-center justify-center bg-[rgba(20,22,28,0.4)] p-6"
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label={title}
        onClick={(e) => e.stopPropagation()}
        className="max-w-full rounded-2xl border border-line bg-bg p-6 shadow-[0_30px_80px_-30px_rgba(0,0,0,0.5)]"
        style={{ width }}
      >
        <div className="mb-1 text-[1.0625rem] font-semibold text-ink">{title}</div>
        {sub && <div className="mb-5 text-[0.8125rem] text-muted">{sub}</div>}
        {children}
      </div>
    </div>
  );
}
