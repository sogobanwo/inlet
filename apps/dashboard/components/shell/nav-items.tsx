export interface NavItem {
  id: string;
  label: string;
  href: string;
  icon: React.ReactNode;
}

const stroke = {
  fill: "none",
  stroke: "currentColor",
  strokeWidth: 2,
  strokeLinecap: "round" as const,
  strokeLinejoin: "round" as const,
};

export const navItems: NavItem[] = [
  {
    id: "overview",
    label: "Overview",
    href: "/overview",
    icon: (
      <svg width="16" height="16" viewBox="0 0 24 24" {...stroke}>
        <rect x="3" y="3" width="7" height="9" />
        <rect x="14" y="3" width="7" height="5" />
        <rect x="14" y="12" width="7" height="9" />
        <rect x="3" y="16" width="7" height="5" />
      </svg>
    ),
  },
  {
    id: "wallets",
    label: "Wallets",
    href: "/wallets",
    icon: (
      <svg width="16" height="16" viewBox="0 0 24 24" {...stroke}>
        <path d="M19 7V5a2 2 0 0 0-2-2H5a2 2 0 0 0 0 4h14a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5" />
        <path d="M17 13h.01" />
      </svg>
    ),
  },
  {
    id: "routes",
    label: "Deposit routes",
    href: "/routes",
    icon: (
      <svg width="16" height="16" viewBox="0 0 24 24" {...stroke}>
        <circle cx="6" cy="6" r="2" />
        <circle cx="18" cy="18" r="2" />
        <path d="M6 8v4a4 4 0 0 0 4 4h6" />
      </svg>
    ),
  },
  {
    id: "transfers",
    label: "Transfers",
    href: "/transfers",
    icon: (
      <svg width="16" height="16" viewBox="0 0 24 24" {...stroke}>
        <path d="M8 3 4 7l4 4" />
        <path d="M4 7h16" />
        <path d="m16 21 4-4-4-4" />
        <path d="M20 17H4" />
      </svg>
    ),
  },
  {
    id: "proofs",
    label: "Proofs",
    href: "/proofs",
    icon: (
      <svg width="16" height="16" viewBox="0 0 24 24" {...stroke}>
        <path d="M12 2 4 6v6c0 5 3.5 8 8 10 4.5-2 8-5 8-10V6Z" />
        <path d="m9 12 2 2 4-4" />
      </svg>
    ),
  },
  {
    id: "webhooks",
    label: "Webhooks",
    href: "/webhooks",
    icon: (
      <svg width="16" height="16" viewBox="0 0 24 24" {...stroke}>
        <path d="M18 16.98h-5.99c-1.1 0-1.95.94-2.48 1.9A4 4 0 0 1 2 17" />
        <path d="m6 17 3.13-5.78c.53-.97.1-2.18-.5-3.1a4 4 0 1 1 6.89-4.06" />
        <path d="m12 6 3.13 5.73C15.66 12.7 16.9 13 18 13a4 4 0 0 1 0 8" />
      </svg>
    ),
  },
  {
    id: "keys",
    label: "API keys",
    href: "/keys",
    icon: (
      <svg width="16" height="16" viewBox="0 0 24 24" {...stroke}>
        <circle cx="7.5" cy="15.5" r="4.5" />
        <path d="m10.7 12.3 8.3-8.3" />
        <path d="m16 5 3 3" />
        <path d="m14 7 3 3" />
      </svg>
    ),
  },
  {
    id: "settings",
    label: "Settings",
    href: "/settings",
    icon: (
      <svg width="16" height="16" viewBox="0 0 24 24" {...stroke}>
        <circle cx="12" cy="12" r="3" />
        <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1Z" />
      </svg>
    ),
  },
];

export function pageTitle(pathname: string): string {
  const item = navItems.find((n) => pathname.startsWith(n.href));
  return item?.label ?? "Inlet";
}
