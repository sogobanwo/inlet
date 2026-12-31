"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { InletWordmark } from "@inlet/brand";
import { useEnv } from "@/components/providers/env-provider";
import { isActive, navItemsFor } from "./nav-items";
import { cn } from "@/lib/utils";

export function MobileNav({ open, onClose }: { open: boolean; onClose: () => void }) {
  const pathname = usePathname();
  const { me } = useEnv();
  if (!open) return null;

  return (
    <div className="fixed inset-0 z-[60] flex flex-col bg-bg p-6 pt-5">
      <div className="mb-6 flex h-11 items-center justify-between">
        <InletWordmark size={24} />
        <button
          type="button"
          aria-label="Close"
          onClick={onClose}
          className="h-10 w-10 cursor-pointer rounded-[9px] border border-hair bg-surface text-lg text-ink"
        >
          ✕
        </button>
      </div>
      {me && <p className="mb-3 px-3 text-sm text-muted">{me.business_name}</p>}
      <nav className="flex flex-col gap-1">
        {navItemsFor(me).map((item) => (
          <Link
            key={item.id}
            href={item.href}
            onClick={onClose}
            className={cn(
              "flex items-center gap-3 rounded-[10px] px-3 py-3 text-base",
              isActive(item, pathname)
                ? "bg-primary-soft font-semibold text-primary"
                : "text-ink",
            )}
          >
            <span className="inline-flex w-5 items-center justify-center">{item.icon}</span>
            {item.label}
          </Link>
        ))}
      </nav>
    </div>
  );
}
