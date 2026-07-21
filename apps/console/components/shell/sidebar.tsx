"use client";

import { useState, useSyncExternalStore } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { InletWordmark, InletIcon } from "@inlet/brand";
import { useTheme } from "next-themes";
import { navItems } from "./nav-items";
import { currentOperator } from "@/lib/data";
import { cn } from "@/lib/utils";

const noopSubscribe = () => () => {};

export function Sidebar() {
  const pathname = usePathname();
  const [collapsed, setCollapsed] = useState(false);

  return (
    <aside
      className="sticky top-0 hidden h-screen flex-none flex-col border-r border-hair bg-surface px-3 py-3.5 transition-[width] duration-150 nav:flex"
      style={{ width: collapsed ? 64 : 236 }}
    >
      <div className="flex h-14 items-center justify-between px-1.5 pb-1">
        <Link
          href="/overview"
          aria-label="Inlet console"
          className="inline-flex items-center gap-2 overflow-hidden"
        >
          {collapsed ? (
            <InletIcon glyph="var(--wordmark)" width={20} height={24} />
          ) : (
            <>
              <InletWordmark size={26} />
              <span className="rounded-[5px] border border-accent-line px-1.5 py-0.5 text-[0.625rem] uppercase tracking-[0.1em] text-accent">
                Staff
              </span>
            </>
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
              {!collapsed && item.badge && (
                <span className="ml-auto rounded-full bg-err-soft px-[7px] py-px font-mono text-[0.6875rem] font-semibold text-err">
                  {item.badge}
                </span>
              )}
            </Link>
          );
        })}
      </nav>

      <div
        className={cn(
          "flex gap-2 border-t border-hair pt-2.5",
          collapsed ? "flex-col items-center" : "items-center",
        )}
      >
        <ThemeToggleButton />
        {collapsed ? (
          <Link
            href="/settings"
            title={currentOperator.name}
            aria-label={`${currentOperator.name}, ${currentOperator.role}`}
            className="flex h-[34px] w-[34px] flex-none items-center justify-center rounded-full bg-accent-soft text-xs font-semibold text-accent-text transition-[filter] hover:brightness-95"
          >
            {currentOperator.name[0]}
          </Link>
        ) : (
          <Link
            href="/settings"
            className="flex h-[34px] flex-1 items-center gap-2 rounded-lg border border-hair px-2 transition-colors hover:border-primary"
          >
            <span className="flex h-6 w-6 flex-none items-center justify-center rounded-full bg-accent-soft text-xs font-semibold text-accent-text">
              {currentOperator.name[0]}
            </span>
            <div className="min-w-0 leading-[1.15]">
              <div className="overflow-hidden text-ellipsis whitespace-nowrap text-[0.8125rem] text-ink">
                {currentOperator.name}
              </div>
              <div className="text-[0.6875rem] capitalize text-muted">{currentOperator.role}</div>
            </div>
          </Link>
        )}
      </div>
    </aside>
  );
}

function ThemeToggleButton() {
  const { theme, setTheme } = useTheme();
  const mounted = useSyncExternalStore(noopSubscribe, () => true, () => false);
  return (
    <button
      type="button"
      aria-label="Toggle theme"
      onClick={() => setTheme(theme === "dark" ? "light" : "dark")}
      className="h-[34px] w-[34px] flex-none cursor-pointer rounded-lg border border-hair bg-bg text-sm text-muted transition-colors hover:text-ink"
    >
      {mounted && theme === "light" ? "☾" : "☀"}
    </button>
  );
}
