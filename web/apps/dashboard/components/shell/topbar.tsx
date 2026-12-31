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
    if (q) router.push(`/dashboard/transfers?memo=${encodeURIComponent(q)}`);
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
          className="flex h-9 w-9 flex-none cursor-pointer items-center justify-center rounded-lg border border-hair bg-surface text-base text-ink nav:hidden"
        >
          ≡
        </button>
        <h1 className="m-0 text-[1.0625rem] font-semibold tracking-[-0.01em] text-ink">
          {pageTitle(pathname)}
        </h1>
        <form
          onSubmit={submitSearch}
          className="ml-2 flex h-9 min-w-0 max-w-[420px] flex-1 items-center gap-2 rounded-[9px] border border-line bg-bg px-3"
        >
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="var(--muted)" strokeWidth="2" strokeLinecap="round">
            <circle cx="11" cy="11" r="8" />
            <path d="m21 21-4.3-4.3" />
          </svg>
          <input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            aria-label="Find transfers by memo"
            placeholder="Find transfers by memo"
            className="min-w-0 flex-1 border-none bg-transparent font-mono text-[0.8125rem] text-ink outline-none placeholder:text-muted/70"
          />
        </form>
      </header>
      <MobileNav open={menuOpen} onClose={() => setMenuOpen(false)} />
    </>
  );
}
