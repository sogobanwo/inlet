"use client";

import { useEffect } from "react";

interface DrawerProps {
  open: boolean;
  onClose: () => void;
  header: React.ReactNode;
  width?: number;
  children: React.ReactNode;
}

/** Right-side sheet with a sticky glass header. */
export function Drawer({ open, onClose, header, width = 520, children }: DrawerProps) {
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
      className="fixed inset-0 z-[70] flex justify-end bg-[rgba(20,22,28,0.4)]"
    >
      <div
        role="dialog"
        aria-modal="true"
        onClick={(e) => e.stopPropagation()}
        className="h-full max-w-full overflow-y-auto border-l border-line bg-bg shadow-[-30px_0_80px_-30px_rgba(0,0,0,0.5)]"
        style={{ width }}
      >
        <div
          className="sticky top-0 z-10 flex items-center justify-between gap-3 border-b border-hair px-[22px] py-4"
          style={{ background: "var(--glass)", backdropFilter: "blur(12px)" }}
        >
          {header}
          <button
            type="button"
            aria-label="Close"
            onClick={onClose}
            className="h-8 w-8 flex-none cursor-pointer rounded-lg border border-hair bg-surface text-muted transition-colors hover:text-ink"
          >
            ✕
          </button>
        </div>
        <div className="p-[22px]">{children}</div>
      </div>
    </div>
  );
}
