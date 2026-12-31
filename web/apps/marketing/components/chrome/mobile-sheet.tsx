"use client";

import Link from "next/link";
import { InletWordmark } from "@inlet/brand";
import { SiteLink } from "@/components/ui/primitives";
import { navLinks, cta } from "@/content/site";

interface MobileSheetProps {
  open: boolean;
  onClose: () => void;
}

export function MobileSheet({ open, onClose }: MobileSheetProps) {
  if (!open) return null;

  return (
    <div className="fixed inset-0 z-[60] flex flex-col bg-bg p-6 pt-5">
      <div className="mb-8 flex h-11 items-center justify-between">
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
      <nav className="flex flex-col">
        {navLinks.map((item) => (
          <Link
            key={item.href}
            href={item.href}
            onClick={onClose}
            className="border-b border-hair py-4 font-display text-[1.75rem] text-ink"
          >
            {item.label}
          </Link>
        ))}
      </nav>
      <SiteLink
        href={cta.primary.href}
        onClick={onClose}
        className="mt-auto rounded-[11px] bg-primary p-[15px] text-center text-base font-semibold text-primary-ink"
      >
        {cta.primary.label}
      </SiteLink>
    </div>
  );
}
