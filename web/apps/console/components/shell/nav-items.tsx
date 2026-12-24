export interface NavItem {
  id: string;
  label: string;
  href: string;
  icon: React.ReactNode;
  badge?: number;
}

const s = {
  fill: "none",
  stroke: "currentColor",
  strokeWidth: 2,
  strokeLinecap: "round" as const,
  strokeLinejoin: "round" as const,
};

export const navItems: NavItem[] = [
  {
    id: "overview", label: "Overview", href: "/overview",
    icon: (
      <svg width="16" height="16" viewBox="0 0 24 24" {...s}>
        <path d="M3 12h4l3 8 4-16 3 8h4" />
      </svg>
    ),
  },
  {
    id: "reconciliation", label: "Reconciliation", href: "/reconciliation", badge: 7,
    icon: (
      <svg width="16" height="16" viewBox="0 0 24 24" {...s}>
        <path d="m3 6 3 3 3-3" />
        <path d="M6 9V4" />
        <path d="M14 5h7" />
        <path d="M14 10h5" />
        <path d="m3 18 3 3 3-3" />
        <path d="M6 21v-5" />
        <path d="M14 17h7" />
        <path d="M14 22h5" />
      </svg>
    ),
  },
  {
    id: "transfers", label: "Transfers", href: "/transfers",
    icon: (
      <svg width="16" height="16" viewBox="0 0 24 24" {...s}>
        <path d="M8 3 4 7l4 4" />
        <path d="M4 7h16" />
        <path d="m16 21 4-4-4-4" />
        <path d="M20 17H4" />
      </svg>
    ),
  },
  {
    id: "tenants", label: "Tenants", href: "/tenants",
    icon: (
      <svg width="16" height="16" viewBox="0 0 24 24" {...s}>
        <path d="M3 21h18" />
        <path d="M5 21V7l8-4v18" />
        <path d="M19 21V11l-6-4" />
      </svg>
    ),
  },
  {
    id: "chain-health", label: "Chain health", href: "/chain-health",
    icon: (
      <svg width="16" height="16" viewBox="0 0 24 24" {...s}>
        <path d="M22 12h-4l-3 9L9 3l-3 9H2" />
      </svg>
    ),
  },
  {
    id: "webhooks-health", label: "Webhooks health", href: "/webhooks-health",
    icon: (
      <svg width="16" height="16" viewBox="0 0 24 24" {...s}>
        <path d="M18 16.98h-5.99c-1.1 0-1.95.94-2.48 1.9A4 4 0 0 1 2 17" />
        <path d="m6 17 3.13-5.78c.53-.97.1-2.18-.5-3.1a4 4 0 1 1 6.89-4.06" />
        <path d="m12 6 3.13 5.73C15.66 12.7 16.9 13 18 13a4 4 0 0 1 0 8" />
      </svg>
    ),
  },
  {
    id: "audit", label: "Audit log", href: "/audit",
    icon: (
      <svg width="16" height="16" viewBox="0 0 24 24" {...s}>
        <path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8Z" />
        <path d="M14 2v6h6" />
        <path d="M9 15h6" />
        <path d="M9 11h2" />
      </svg>
    ),
  },
  {
    id: "settings", label: "Settings", href: "/settings",
    icon: (
      <svg width="16" height="16" viewBox="0 0 24 24" {...s}>
        <circle cx="12" cy="12" r="3" />
        <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1Z" />
      </svg>
    ),
  },
];

export function pageTitle(pathname: string): string {
  const item = navItems.find((n) => pathname.startsWith(n.href));
  return item?.label ?? "Inlet Console";
}
