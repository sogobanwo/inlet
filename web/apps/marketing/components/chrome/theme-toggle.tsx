"use client";

import { useSyncExternalStore } from "react";
import { useTheme } from "next-themes";

const noopSubscribe = () => () => {};

export function ThemeToggle() {
  const { theme, setTheme } = useTheme();
  // true after hydration; keeps server and first client render identical
  const mounted = useSyncExternalStore(
    noopSubscribe,
    () => true,
    () => false,
  );

  return (
    <button
      type="button"
      aria-label="Toggle theme"
      onClick={() => setTheme(theme === "dark" ? "light" : "dark")}
      className="inline-flex h-[38px] w-[38px] cursor-pointer items-center justify-center rounded-[9px] border border-hair bg-surface text-[15px] text-muted transition-colors hover:border-line hover:text-ink"
    >
      {mounted && theme === "dark" ? "☀" : "☾"}
    </button>
  );
}
