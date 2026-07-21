"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { InletWordmark } from "@inlet/brand";
import { navItems } from "./nav-items";
import { cn } from "@/lib/utils";

export function MobileNav({ open, onClose }: { open: boolean; onClose: () => void }) {
  const pathname = usePathname();
  if (!open) return null;

  return (
    <div className="fixed inset-0 z-[60] flex flex-col bg-bg p-6 pt-5">
      <div className="mb-6 flex h-11 items-center justify-between">
        <div className="flex items-center gap-2">
          <InletWordmark size={24} />
          <span className="rounded-[5px] border border-accent-line px-1.5 py-0.5 text-[0.625rem] uppercase tracking-[0.1em] text-accent">
            Staff
          </span>
        </div>
        <button
          type="button"
          aria-label="Close"
          onClick={onClose}
          className="h-10 w-10 cursor-pointer rounded-[9px] border border-hair bg-surface text-lg text-ink"
        >
          ✕
        </button>
      </div>
      <nav className="flex flex-col gap-1">
        {navItems.map((item) => (
          <Link
            key={item.id}
            href={item.href}
            onClick={onClose}
            className={cn(
              "flex items-center gap-3 rounded-[10px] px-3 py-3 text-base",
              pathname.startsWith(item.href)
                ? "bg-primary-soft font-semibold text-primary"
                : "text-ink",
            )}
          >
            <span className="inline-flex w-5 items-center justify-center">{item.icon}</span>
            {item.label}
            {item.badge && (
              <span className="ml-auto rounded-full bg-err-soft px-2 py-0.5 font-mono text-xs font-semibold text-err">
                {item.badge}
              </span>
            )}
          </Link>
        ))}
      </nav>
    </div>
  );
}
