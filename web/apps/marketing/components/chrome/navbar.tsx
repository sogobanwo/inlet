"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { InletWordmark } from "@inlet/brand";
import { SiteLink } from "@/components/ui/primitives";
import { navLinks, cta } from "@/content/site";
import { ThemeToggle } from "./theme-toggle";
import { MobileSheet } from "./mobile-sheet";

export function Navbar() {
  const [scrolled, setScrolled] = useState(false);
  const [menuOpen, setMenuOpen] = useState(false);

  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 12);
    onScroll();
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, []);

  return (
    <>
      <header
        className="sticky top-0 z-[100] transition-[background-color,border-color] duration-250 ease-out"
        style={{
          background: scrolled ? "var(--glass)" : "transparent",
          backdropFilter: scrolled ? "blur(12px)" : "none",
          borderBottom: `1px solid ${scrolled ? "var(--hair)" : "transparent"}`,
        }}
      >
        <div className="mx-auto flex h-16 max-w-[1200px] items-center justify-between gap-6 px-6">
          <Link href="/" aria-label="Inlet home" className="inline-flex items-center">
            <InletWordmark size={32} />
          </Link>
          <nav className="hidden items-center gap-1 nav:flex">
            {navLinks.map((item) => (
              <SiteLink
                key={item.href}
                href={item.href}
                className="rounded-lg px-3.5 py-2 text-[0.9375rem] text-muted transition-colors hover:bg-[var(--hover)] hover:text-ink"
              >
                {item.label}
              </SiteLink>
            ))}
          </nav>
          <div className="flex items-center gap-2.5">
            <button
              type="button"
              aria-label="Menu"
              onClick={() => setMenuOpen(true)}
              className="inline-flex h-[38px] w-[38px] cursor-pointer items-center justify-center rounded-[9px] border border-hair bg-surface text-lg text-ink nav:hidden"
            >
              ≡
            </button>
            <ThemeToggle />
            <SiteLink
              href={cta.signIn.href}
              className="hidden whitespace-nowrap rounded-lg px-3 py-2 text-[0.9375rem] text-muted transition-colors hover:text-ink nav:block"
            >
              {cta.signIn.label}
            </SiteLink>
            <SiteLink
              href={cta.primary.href}
              className="hidden whitespace-nowrap rounded-[9px] bg-primary min-[390px]:block px-4 py-[9px] text-[0.9375rem] font-medium text-primary-ink transition-[filter] hover:brightness-[1.08]"
            >
              {cta.primary.label}
            </SiteLink>
          </div>
        </div>
      </header>
      <MobileSheet open={menuOpen} onClose={() => setMenuOpen(false)} />
    </>
  );
}
