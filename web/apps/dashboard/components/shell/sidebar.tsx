"use client";

import { useState, useSyncExternalStore } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { InletWordmark, InletIcon } from "@inlet/brand";
import { useTheme } from "next-themes";
import { useEnv } from "@/components/providers/env-provider";
import { isActive, navItemsFor } from "./nav-items";
import { SignOutButton } from "./sign-out-button";
import { cn } from "@/lib/utils";

export function Sidebar() {
  const pathname = usePathname();
  const [collapsed, setCollapsed] = useState(false);
  const { env, me } = useEnv();
  const { theme, setTheme } = useTheme();

  return (
    <aside
      className="sticky top-0 hidden h-screen flex-none flex-col border-r border-hair bg-surface px-3 py-3.5 transition-[width] duration-150 nav:flex"
      style={{ width: collapsed ? 64 : 240 }}
    >
      <div className="flex h-14 items-center justify-between px-1.5 pb-1">
        <Link href="/dashboard" aria-label="Inlet overview" className="inline-flex items-center overflow-hidden">
          {collapsed ? (
            <InletIcon glyph="var(--wordmark)" width={20} height={24} />
          ) : (
            <InletWordmark size={28} />
          )}
        </Link>
        <button
          type="button"
          aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"}
          onClick={() => setCollapsed((c) => !c)}
          className={cn(
            "inline-flex h-[26px] w-[26px] cursor-pointer items-center justify-center rounded-[7px] border border-hair bg-bg text-[13px] text-muted",
            collapsed && "hidden",
          )}
        >
          «
        </button>
      </div>

      <nav className="mt-2.5 flex flex-1 flex-col gap-0.5">
        {collapsed && (
          <button
            type="button"
            aria-label="Expand sidebar"
            onClick={() => setCollapsed(false)}
            className="mb-1 inline-flex h-[26px] cursor-pointer items-center justify-center rounded-[7px] border border-hair bg-bg text-[13px] text-muted"
          >
            »
          </button>
        )}
        {navItemsFor(me).map((item) => {
          const active = isActive(item, pathname);
          return (
            <Link
              key={item.id}
              href={item.href}
              title={item.label}
              className={cn(
                "flex items-center gap-2.5 overflow-hidden whitespace-nowrap rounded-[9px] px-2.5 py-[9px] text-sm transition-colors",
                active
                  ? "bg-primary-soft font-semibold text-primary"
                  : "text-muted hover:bg-[var(--hover)] hover:text-ink",
              )}
            >
              <span className="inline-flex w-5 flex-none items-center justify-center">{item.icon}</span>
              {!collapsed && <span>{item.label}</span>}
            </Link>
          );
        })}
      </nav>

      <div className="flex flex-col gap-2.5 border-t border-hair pt-2.5">
        {me && !collapsed && (
          <div className="px-2.5 text-[0.8125rem] leading-snug">
            <div className="truncate font-semibold text-ink" title={me.business_name}>{me.business_name}</div>
            <div className="truncate text-muted" title={me.email}>{me.name}</div>
          </div>
        )}
        <div
          title={env === "sandbox" ? "Sandbox" : "Live"}
          className={cn(
            "flex items-center gap-2 rounded-[9px] border px-2.5 py-[9px] text-[0.8125rem] text-ink",
            env === "sandbox" ? "border-accent-line bg-accent-soft" : "border-hair bg-bg",
          )}
        >
          <span
            className={cn("h-2 w-2 flex-none rounded-full", env === "sandbox" ? "bg-accent" : "bg-ok")}
          />
          {!collapsed && (env === "sandbox" ? "Sandbox" : "Live")}
        </div>
        <div className={cn("flex gap-2", collapsed ? "flex-col items-center" : "items-center")}>
          <button
            type="button"
            aria-label="Toggle theme"
            onClick={() => setTheme(theme === "dark" ? "light" : "dark")}
            className={cn(
              "h-[34px] cursor-pointer rounded-lg border border-hair bg-bg text-sm text-muted transition-colors hover:text-ink",
              collapsed ? "w-[34px] flex-none" : "flex-1",
            )}
          >
            <ThemeIcon />
          </button>
          <SignOutButton
            className={cn(
              "h-[34px] cursor-pointer rounded-lg border border-hair bg-bg text-[0.8125rem] text-ink transition-colors hover:border-primary",
              collapsed ? "w-[34px] flex-none" : "flex-[2]",
            )}
          >
            {collapsed ? "⏻" : "Sign out"}
          </SignOutButton>
        </div>
      </div>
    </aside>
  );
}

const noopSubscribe = () => () => {};

function ThemeIcon() {
  const mounted = useSyncExternalStore(
    noopSubscribe,
    () => true,
    () => false,
  );
  const { theme } = useTheme();
  return <span>{mounted && theme === "dark" ? "☀" : "☾"}</span>;
}
