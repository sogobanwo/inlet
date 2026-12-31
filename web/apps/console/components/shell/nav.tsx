"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useTheme } from "next-themes";
import { InletWordmark } from "@inlet/brand";
import { useMember } from "@/components/providers/member-provider";
import { useToast } from "@/components/providers/toast-provider";
import { Btn } from "@/components/ui/kit";
import { useTokens, useUnmatched } from "@/lib/api";
import { roleNames } from "@/lib/roles";
import { cn } from "@/lib/utils";

const navItems = [
  { href: "/overview", label: "Overview" },
  { href: "/reconciliation", label: "Unmatched deposits" },
  { href: "/transfers", label: "Transfers" },
  { href: "/tokens", label: "Tokens" },
  { href: "/customers", label: "Customers" },
  { href: "/addresses", label: "Deposit addresses" },
  { href: "/health", label: "Health" },
  { href: "/audit", label: "Audit log" },
  { href: "/team", label: "Team" },
];

export function Brand() {
  return (
    <Link href="/overview" aria-label="Inlet staff" className="inline-flex items-center gap-2">
      <InletWordmark size={26} />
      <span className="rounded-[5px] border border-accent-line px-1.5 py-0.5 text-xs text-accent-text">Staff</span>
    </Link>
  );
}

/** The links and account controls, shared by the sidebar and the phone menu. */
export function Nav({ onNavigate }: { onNavigate?: () => void }) {
  const pathname = usePathname();
  const member = useMember();
  const toast = useToast();
  const { resolvedTheme, setTheme } = useTheme();
  // What is waiting for a person to decide.
  const waiting: Record<string, number | undefined> = {
    "/reconciliation": useUnmatched().data?.length,
    "/tokens": useTokens().data?.filter((t) => !t.verified && t.transfer_count > 0).length,
  };

  async function signOut() {
    const res = await fetch("/staff/api/session", { method: "DELETE" }).catch(() => null);
    // A full page load also drops this account's cached data.
    if (res?.ok) window.location.assign("/staff/signin");
    else toast("Sign out didn't work. Try again.");
  }

  return (
    <>
      <nav className="flex flex-1 flex-col gap-0.5">
        {navItems.map(({ href, label }) => {
          const active = pathname.startsWith(href);
          return (
            <Link
              key={href}
              href={href}
              onClick={onNavigate}
              aria-current={active ? "page" : undefined}
              className={cn(
                "flex items-center justify-between rounded-[9px] px-3 py-[9px] text-sm transition-colors",
                active ? "bg-primary-soft font-semibold text-primary" : "text-muted hover:bg-[var(--hover)] hover:text-ink",
              )}
            >
              {label}
              {Boolean(waiting[href]) && (
                <span className="rounded-full bg-err-soft px-[7px] py-px text-xs font-semibold text-err">
                  {waiting[href]}<span className="sr-only"> waiting</span>
                </span>
              )}
            </Link>
          );
        })}
      </nav>
      <div className="border-t border-hair pt-3">
        <div className="px-1 text-[0.8125rem] break-words text-ink">{member.display_name || member.email}</div>
        <div className="mb-3 px-1 text-xs text-muted">{roleNames[member.role]}</div>
        <div className="flex gap-2">
          <Btn variant="secondary" className="flex-1 px-2 text-[0.8125rem]" onClick={signOut}>Sign out</Btn>
          <Btn
            variant="secondary"
            aria-label="Switch between light and dark"
            className="px-3"
            onClick={() => setTheme(resolvedTheme === "dark" ? "light" : "dark")}
          >
            ◐
          </Btn>
        </div>
      </div>
    </>
  );
}
