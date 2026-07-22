"use client";

import { useState } from "react";
import { Check, Copy } from "lucide-react";
import { cn } from "@/lib/utils";

const managers = [
  { id: "npm", label: "npm", cmd: "npm install" },
  { id: "pnpm", label: "pnpm", cmd: "pnpm add" },
  { id: "yarn", label: "yarn", cmd: "yarn add" },
  { id: "bun", label: "bun", cmd: "bun add" },
] as const;

/** Package-manager install tabs with a copy button. */
export function InstallCommand({ package: pkg }: { package: string }) {
  const [active, setActive] = useState<(typeof managers)[number]["id"]>("npm");
  const [copied, setCopied] = useState(false);

  const command = `${managers.find((m) => m.id === active)!.cmd} ${pkg}`;

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(command);
    } catch {
      // clipboard unavailable
    }
    setCopied(true);
    setTimeout(() => setCopied(false), 1600);
  };

  return (
    <div className="not-prose my-4 overflow-hidden rounded-lg border border-fd-border bg-fd-card">
      <div className="flex items-center justify-between border-b border-fd-border px-2">
        <div className="flex">
          {managers.map((m) => (
            <button
              key={m.id}
              type="button"
              onClick={() => setActive(m.id)}
              className={cn(
                "border-b-2 px-3 py-2 text-xs font-medium transition-colors",
                active === m.id
                  ? "border-fd-primary text-fd-foreground"
                  : "border-transparent text-fd-muted-foreground hover:text-fd-foreground",
              )}
            >
              {m.label}
            </button>
          ))}
        </div>
        <button
          type="button"
          onClick={copy}
          aria-label="Copy install command"
          className="inline-flex h-7 w-7 items-center justify-center rounded-md text-fd-muted-foreground transition-colors hover:bg-fd-muted hover:text-fd-foreground"
        >
          {copied ? (
            <Check className="h-3.5 w-3.5 text-emerald-500" />
          ) : (
            <Copy className="h-3.5 w-3.5" />
          )}
        </button>
      </div>
      <pre className="overflow-x-auto px-4 py-3 font-mono text-sm text-fd-foreground">
        {command}
      </pre>
    </div>
  );
}
