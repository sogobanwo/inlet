"use client";

import { useState } from "react";
import { usePathname, useRouter } from "next/navigation";
import { pageTitle } from "./nav-items";
import { MobileNav } from "./mobile-nav";

export function Topbar() {
  const pathname = usePathname();
  const router = useRouter();
  const [query, setQuery] = useState("");
  const [menuOpen, setMenuOpen] = useState(false);

  const submitSearch = (e: React.FormEvent) => {
    e.preventDefault();
    const q = query.trim();
    if (q) router.push(`/transfers?q=${encodeURIComponent(q)}`);
  };

  return (
    <>
      <header
        className="sticky top-0 z-30 flex h-[60px] items-center gap-4 border-b border-hair px-6"
        style={{ background: "var(--glass)", backdropFilter: "blur(12px)" }}
      >
        <button
          type="button"
          aria-label="Menu"
          onClick={() => setMenuOpen(true)}
          className="flex h-9 w-9 cursor-pointer items-center justify-center rounded-lg border border-hair bg-surface text-base text-ink nav:hidden"
        >
          ≡
        </button>
        <h1 className="m-0 flex items-center gap-2.5 text-[1.0625rem] font-semibold tracking-[-0.01em] text-ink">
          {pageTitle(pathname)}
          <span className="rounded-[5px] border border-accent-line bg-accent-soft px-[7px] py-0.5 text-[0.6875rem] font-medium uppercase tracking-[0.08em] text-accent-text">
            Staff console
          </span>
        </h1>
        <form
          onSubmit={submitSearch}
          className="ml-2 flex h-9 max-w-[440px] flex-1 items-center gap-2 rounded-[9px] border border-line bg-bg px-3"
        >
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="var(--muted)" strokeWidth="2" strokeLinecap="round">
            <circle cx="11" cy="11" r="8" />
            <path d="m21 21-4.3-4.3" />
          </svg>
          <input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search all tenants: tx hash, memo, tenant, address…"
            className="flex-1 border-none bg-transparent font-mono text-[0.8125rem] text-ink outline-none placeholder:text-muted/70"
          />
          <span className="rounded-[5px] border border-hair px-[5px] py-px font-mono text-[0.6875rem] text-muted">
            /
          </span>
        </form>
        <div className="ml-auto flex items-center gap-2.5">
          <div className="flex items-center gap-[7px] rounded-lg border border-hair px-[11px] py-[7px] text-[0.8125rem] text-muted">
            <span className="h-[7px] w-[7px] rounded-full bg-ok" />
            production · eu-west
          </div>
          <button
            type="button"
            aria-label="Alerts"
            className="relative h-9 w-9 cursor-pointer rounded-[9px] border border-hair bg-surface text-muted transition-colors hover:text-ink"
          >
            <svg className="mx-auto" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
              <path d="M10.3 21a1.94 1.94 0 0 0 3.4 0" />
              <path d="M21 19a2 2 0 0 0-2-2v-4a7 7 0 1 0-14 0v4a2 2 0 0 0-2 2Z" />
            </svg>
            <span className="absolute right-[9px] top-2 h-1.5 w-1.5 rounded-full bg-err" />
          </button>
        </div>
      </header>
      <MobileNav open={menuOpen} onClose={() => setMenuOpen(false)} />
    </>
  );
}
