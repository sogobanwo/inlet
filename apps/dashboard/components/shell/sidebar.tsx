"use client";

import { useState, useSyncExternalStore } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { InletWordmark, InletIcon } from "@inlet/brand";
import { useTheme } from "next-themes";
import { useEnv } from "@/components/providers/env-provider";
import { navItems } from "./nav-items";
import { cn } from "@/lib/utils";

export function Sidebar() {
  const pathname = usePathname();
  const [collapsed, setCollapsed] = useState(false);
  const { env, toggleEnv } = useEnv();
  const { theme, setTheme } = useTheme();

  return (
    <aside
      className="sticky top-0 hidden h-screen flex-none flex-col border-r border-hair bg-surface px-3 py-3.5 transition-[width] duration-150 nav:flex"
      style={{ width: collapsed ? 64 : 240 }}
    >
      <div className="flex h-14 items-center justify-between px-1.5 pb-1">
        <Link href="/overview" aria-label="Inlet overview" className="inline-flex items-center overflow-hidden">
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
        {navItems.map((item) => {
          const active = pathname.startsWith(item.href);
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
        <button
          type="button"
          title="Switch environment"
          onClick={toggleEnv}
          className={cn(
            "flex w-full cursor-pointer items-center gap-2 rounded-[9px] border px-2.5 py-[9px] text-[0.8125rem] text-ink",
            env === "sandbox" ? "border-accent-line bg-accent-soft" : "border-hair bg-bg",
          )}
        >
          <span
            className={cn("h-2 w-2 flex-none rounded-full", env === "sandbox" ? "bg-accent" : "bg-ok")}
          />
          {!collapsed && (
            <span className="flex flex-1 items-center gap-1.5">
              {env === "sandbox" ? "Sandbox" : "Live"}
              <span className="ml-auto text-[0.6875rem] text-muted">switch</span>
            </span>
          )}
        </button>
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
          {collapsed ? (
            <Link
              href="/settings"
              title="Ava Chen"
              aria-label="Ava Chen, profile"
              className="flex h-[34px] w-[34px] flex-none items-center justify-center rounded-full bg-primary-soft text-xs font-semibold text-primary transition-[filter] hover:brightness-95"
            >
              A
            </Link>
          ) : (
            <Link
              href="/settings"
              title="Ava Chen"
              className="flex h-[34px] flex-[2] items-center gap-2 rounded-lg border border-hair px-2 transition-colors hover:border-primary"
            >
              <span className="flex h-6 w-6 flex-none items-center justify-center rounded-full bg-primary-soft text-xs font-semibold text-primary">
                A
              </span>
              <span className="overflow-hidden text-ellipsis whitespace-nowrap text-[0.8125rem] text-ink">
                Ava Chen
              </span>
            </Link>
          )}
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
